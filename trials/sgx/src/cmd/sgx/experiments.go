package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"sync"

	"github.com/spf13/cobra"
)

var experimentsCmd = &cobra.Command{
	Use:           "experiments",
	Short:         "inspect statsig experiments",
	SilenceErrors: true,
	SilenceUsage:  true,
}

// expListFlags is the per-invocation bag for `experiments list`.
type expListFlags struct {
	Status        string
	Tags          string
	Team          string
	Stale         string
	Type          string
	CreatedAfter  string
	CreatedBefore string
	Creator       string
	Owner         string
	Since         string
}

var expList expListFlags

var experimentsListCmd = &cobra.Command{
	Use:           "list",
	Short:         "list experiments (paginated)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		rc, err := buildContext(nil)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"experiments.list", err, effectiveFormat())
			return errSeeEnvelope()
		}
		q := url.Values{}
		setIfNonEmpty(q, "status", expList.Status)
		setIfNonEmpty(q, "tags", expList.Tags)
		setIfNonEmpty(q, "team", expList.Team)
		setIfNonEmpty(q, "stale", expList.Stale)
		setIfNonEmpty(q, "type", expList.Type)
		setIfNonEmpty(q, "created_after", expList.CreatedAfter)
		setIfNonEmpty(q, "created_before", expList.CreatedBefore)
		setIfNonEmpty(q, "creator", expList.Creator)

		r, err := getPaged(rc, "/console/v1/experiments", q)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"experiments.list", err, rc.format)
			return errSeeEnvelope()
		}
		// Client-side filters per spec.
		filtered := applyOwnerSinceFilter(r.Data, expList.Owner, expList.Since)
		return rc.renderSuccess("experiments.list", rawOrNil(filtered), rawOrNil(r.Pagination))
	},
}

// applyOwnerSinceFilter applies the two client-side filters (--owner
// substring match against creatorName/creatorEmail, --since date floor
// against lastModifiedTime/createdTime). When both are empty, the raw
// data is returned untouched.
func applyOwnerSinceFilter(data json.RawMessage, owner, since string) json.RawMessage {
	if owner == "" && since == "" {
		return data
	}
	var rows []map[string]interface{}
	if err := json.Unmarshal(data, &rows); err != nil {
		return data // not an array; nothing to filter
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		if owner != "" {
			cn, _ := row["creatorName"].(string)
			ce, _ := row["creatorEmail"].(string)
			if !containsFold(cn, owner) && !containsFold(ce, owner) {
				continue
			}
		}
		if since != "" {
			lm, _ := row["lastModifiedTime"].(string)
			ct, _ := row["createdTime"].(string)
			latest := lm
			if ct > latest {
				latest = ct
			}
			if latest != "" && latest < since {
				continue
			}
		}
		out = append(out, row)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return data
	}
	return b
}

// rawOrNil returns nil when the RawMessage is empty so JSON encoders
// emit `null` instead of an empty string.
func rawOrNil(r json.RawMessage) interface{} {
	if len(r) == 0 {
		return nil
	}
	return r
}

// setIfNonEmpty adds k=v to q only when v is not empty.
func setIfNonEmpty(q url.Values, k, v string) {
	if v != "" {
		q.Set(k, v)
	}
}

// containsFold is a case-insensitive ASCII substring check.
func containsFold(s, sub string) bool {
	if sub == "" {
		return true
	}
	ls := toLower(s)
	lp := toLower(sub)
	if len(lp) > len(ls) {
		return false
	}
	for i := 0; i+len(lp) <= len(ls); i++ {
		if ls[i:i+len(lp)] == lp {
			return true
		}
	}
	return false
}

func toLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

var experimentsGetCmd = &cobra.Command{
	Use:           "get <id>",
	Short:         "fetch a single experiment",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("experiments.get", "/console/v1/experiments/"+id, nil,
			map[string]interface{}{"id": id})
	},
}

var experimentsContextCmd = &cobra.Command{
	Use:           "context <id>",
	Short:         "fetch experiment context",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("experiments.context", "/console/v1/experiments/"+id+"/context", nil,
			map[string]interface{}{"id": id})
	},
}

// expPulseFlags carries the pulse-statistical flags.
type expPulseFlags struct {
	Cuped             bool
	NoCuped           bool
	Confidence        int
	Date              string
	BonferroniVariant string
	BonferroniMetric  string
	BonferroniWeight  string
	BHMetric          string
	BHVariant         string
	Control           string
	Test              string
}

var expPulse expPulseFlags

var experimentsPulseCmd = &cobra.Command{
	Use:           "pulse <id>",
	Short:         "fetch experiment pulse results",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		rc, err := buildContext(map[string]interface{}{"id": id})
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"experiments.pulse", err, effectiveFormat())
			return errSeeEnvelope()
		}
		control, test := expPulse.Control, expPulse.Test
		if control == "" || test == "" {
			rc, rcontrol, rtest := resolveGroups(rc, id)
			_ = rc
			if control == "" {
				control = rcontrol
			}
			if test == "" {
				test = rtest
			}
		}
		q := pulseQuery(expPulse.Cuped, expPulse.NoCuped, expPulse.Confidence, expPulse.Date, control, test)
		setIfNonEmpty(q, "bonferroniVariant", expPulse.BonferroniVariant)
		setIfNonEmpty(q, "bonferroniMetric", expPulse.BonferroniMetric)
		setIfNonEmpty(q, "bonferroniWeight", expPulse.BonferroniWeight)
		setIfNonEmpty(q, "bhMetric", expPulse.BHMetric)
		setIfNonEmpty(q, "bhVariant", expPulse.BHVariant)

		r, err := rc.client.Get(rc.ctx, "/console/v1/experiments/"+id+"/pulse_results", q)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"experiments.pulse", err, rc.format)
			return errSeeEnvelope()
		}
		return rc.renderSuccess("experiments.pulse", rawOrNil(r.Data), rawOrNil(r.Pagination))
	},
}

// pulseQuery builds the shared statistical query params for any pulse
// endpoint: cuped (default true, --no-cuped overrides), confidence,
// optional date, and optional explicit control/test group ids.
func pulseQuery(cuped, noCuped bool, confidence int, date, control, test string) url.Values {
	q := url.Values{}
	useCuped := cuped && !noCuped
	q.Set("cuped", strconv.FormatBool(useCuped))
	if confidence != 0 {
		q.Set("confidenceIntervalLevel", strconv.Itoa(confidence))
	}
	setIfNonEmpty(q, "date", date)
	setIfNonEmpty(q, "controlGroupID", control)
	setIfNonEmpty(q, "testGroupID", test)
	return q
}

// resolveGroups GETs the experiment config to extract the control group id
// (api's controlGroupID) and the first non-control group as the test group.
// When more than one test group exists, a warning naming all candidates is
// printed to stderr. Failures are non-fatal — empty ids are returned and
// the caller proceeds (the api will 400, with a hint to omit --control/--test).
func resolveGroups(rc *runContext, id string) (*runContext, string, string) {
	r, err := rc.client.Get(rc.ctx, "/console/v1/experiments/"+id, nil)
	if err != nil {
		return rc, "", ""
	}
	// rc.client.Get already unwraps the envelope's `data` field, so r.Data
	// is the experiment object itself.
	var exp struct {
		ControlGroupID string `json:"controlGroupID"`
		Groups         []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(r.Data, &exp); err != nil {
		return rc, "", ""
	}
	control := exp.ControlGroupID
	var testCandidates []string
	for _, g := range exp.Groups {
		if g.ID != control {
			testCandidates = append(testCandidates, g.ID)
		}
	}
	test := ""
	if len(testCandidates) > 0 {
		test = testCandidates[0]
	}
	if len(testCandidates) > 1 {
		fmt.Fprintf(os.Stderr,
			"auto-resolved: multiple test groups for %s %v — selecting %q\n",
			id, testCandidates, test)
	}
	return rc, control, test
}

var experimentsInspectCmd = &cobra.Command{
	Use:           "inspect <id>",
	Short:         "fetch experiment + pulse + context in parallel",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		rc, err := buildContext(map[string]interface{}{"id": id})
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"experiments.inspect", err, effectiveFormat())
			return errSeeEnvelope()
		}
		merged, err := inspectFetch(rc, id)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"experiments.inspect", err, rc.format)
			return errSeeEnvelope()
		}
		b, err := json.Marshal(merged)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"experiments.inspect", err, rc.format)
			return errSeeEnvelope()
		}
		return rc.renderSuccess("experiments.inspect", json.RawMessage(b), nil)
	},
}

// inspectFetch fans out the six experiment endpoints in parallel. The
// experiment config is fatal; every other section is non-fatal and becomes
// json null on failure. If the initial pulse fetch fails (typically because
// groups were unresolved) it is retried once after auto-resolving groups.
func inspectFetch(rc *runContext, id string) (map[string]json.RawMessage, error) {
	base := "/console/v1/experiments/" + id
	out := map[string]json.RawMessage{
		"experiment": json.RawMessage("null"),
		"pulse":      json.RawMessage("null"),
		"exposures":  json.RawMessage("null"),
		"context":    json.RawMessage("null"),
		"overrides":  json.RawMessage("null"),
		"versions":   json.RawMessage("null"),
	}

	// Experiment config is fatal — fetch it first and bail on error.
	expResp, err := rc.client.Get(rc.ctx, base, nil)
	if err != nil {
		return nil, err
	}
	out["experiment"] = rawOrNull(expResp.Data)

	var wg sync.WaitGroup
	var mu sync.Mutex

	fetchSection := func(key, path string, query url.Values) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := rc.client.Get(rc.ctx, path, query)
			if err == nil {
				mu.Lock()
				out[key] = rawOrNull(r.Data)
				mu.Unlock()
			}
		}()
	}

	pulseQ := pulseQuery(true, false, 95, "", "", "")
	wg.Add(1)
	go func() {
		defer wg.Done()
		r, err := rc.client.Get(rc.ctx, base+"/pulse_results", pulseQ)
		if err != nil {
			// retry once after auto-resolving groups.
			_, control, test := resolveGroups(rc, id)
			rq := pulseQuery(true, false, 95, "", control, test)
			if r2, err2 := rc.client.Get(rc.ctx, base+"/pulse_results", rq); err2 == nil {
				mu.Lock()
				out["pulse"] = rawOrNull(r2.Data)
				mu.Unlock()
			}
			return
		}
		mu.Lock()
		out["pulse"] = rawOrNull(r.Data)
		mu.Unlock()
	}()

	fetchSection("exposures", base+"/cumulative_exposures", nil)
	fetchSection("context", base+"/context", nil)
	fetchSection("overrides", base+"/overrides", nil)
	fetchSection("versions", base+"/versions", nil)

	wg.Wait()
	return out, nil
}

// rawOrNull returns json null when the data is empty, else the raw bytes.
func rawOrNull(r json.RawMessage) json.RawMessage {
	if len(r) == 0 {
		return json.RawMessage("null")
	}
	return r
}

var experimentsExposuresCmd = &cobra.Command{
	Use:           "exposures <id>",
	Short:         "fetch experiment cumulative exposures",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("experiments.exposures",
			"/console/v1/experiments/"+id+"/cumulative_exposures", nil,
			map[string]interface{}{"id": id})
	},
}

var experimentsVersionsCmd = &cobra.Command{
	Use:           "versions <id>",
	Short:         "fetch experiment versions (paginated)",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchList("experiments.versions",
			"/console/v1/experiments/"+id+"/versions", nil,
			map[string]interface{}{"id": id})
	},
}

var experimentsOverridesCmd = &cobra.Command{
	Use:           "overrides <id>",
	Short:         "fetch experiment overrides",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("experiments.overrides",
			"/console/v1/experiments/"+id+"/overrides", nil,
			map[string]interface{}{"id": id})
	},
}

func init() {
	lf := experimentsListCmd.Flags()
	lf.StringVar(&expList.Status, "status", "", "filter by status")
	lf.StringVar(&expList.Tags, "tags", "", "filter by tags (comma-separated)")
	lf.StringVar(&expList.Team, "team", "", "filter by team")
	lf.StringVar(&expList.Stale, "stale", "", "filter by stale flag")
	lf.StringVar(&expList.Type, "type", "", "filter by experiment type")
	lf.StringVar(&expList.CreatedAfter, "created-after", "", "filter by created-after date")
	lf.StringVar(&expList.CreatedBefore, "created-before", "", "filter by created-before date")
	lf.StringVar(&expList.Creator, "creator", "", "filter by creator (server-side)")
	lf.StringVar(&expList.Owner, "owner", "", "client-side substring filter on creatorName/creatorEmail")
	lf.StringVar(&expList.Since, "since", "", "client-side YYYY-MM-DD floor on last-modified/created")

	pf := experimentsPulseCmd.Flags()
	pf.BoolVar(&expPulse.Cuped, "cuped", true, "request CUPED-adjusted pulse results")
	pf.BoolVar(&expPulse.NoCuped, "no-cuped", false, "disable CUPED adjustment")
	pf.IntVar(&expPulse.Confidence, "confidence", 95, "confidence interval percentage")
	pf.StringVar(&expPulse.Date, "date", "", "date to fetch pulse results for")
	pf.StringVar(&expPulse.BonferroniVariant, "bonferroni-variant", "", "Bonferroni variant correction")
	pf.StringVar(&expPulse.BonferroniMetric, "bonferroni-metric", "", "Bonferroni metric correction")
	pf.StringVar(&expPulse.BonferroniWeight, "bonferroni-weight", "", "Bonferroni weight")
	pf.StringVar(&expPulse.BHMetric, "bh-metric", "", "Benjamini-Hochberg metric correction")
	pf.StringVar(&expPulse.BHVariant, "bh-variant", "", "Benjamini-Hochberg variant correction")
	pf.StringVar(&expPulse.Control, "control", "", "explicit control group id")
	pf.StringVar(&expPulse.Test, "test", "", "explicit test group id")

	experimentsCmd.AddCommand(
		experimentsListCmd,
		experimentsGetCmd,
		experimentsContextCmd,
		experimentsPulseCmd,
		experimentsInspectCmd,
		experimentsExposuresCmd,
		experimentsVersionsCmd,
		experimentsOverridesCmd,
	)
	rootCmd.AddCommand(experimentsCmd)
}
