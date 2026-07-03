package main

import (
	"encoding/json"
	"net/url"
	"os"
	"strconv"
	"sync"

	"github.com/spf13/cobra"
)

var gatesCmd = &cobra.Command{
	Use:           "gates",
	Short:         "inspect statsig feature gates",
	SilenceErrors: true,
	SilenceUsage:  true,
}

type gatesListFlagsT struct {
	Type            string
	TypeReason      string
	Tags            string
	IDType          string
	IncludeArchived bool
}

var gatesListFlags gatesListFlagsT

var gatesListCmd = &cobra.Command{
	Use:           "list",
	Short:         "list feature gates (paginated)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		q := url.Values{}
		setIfNonEmpty(q, "type", gatesListFlags.Type)
		setIfNonEmpty(q, "typeReason", gatesListFlags.TypeReason)
		setIfNonEmpty(q, "tags", gatesListFlags.Tags)
		setIfNonEmpty(q, "idType", gatesListFlags.IDType)
		if gatesListFlags.IncludeArchived {
			q.Set("includeArchived", "true")
		}
		return fetchList("gates.list", "/console/v1/gates", q, nil)
	},
}

var gatesGetCmd = &cobra.Command{
	Use:           "get <id>",
	Short:         "fetch a single feature gate",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("gates.get", "/console/v1/gates/"+id, nil,
			map[string]interface{}{"id": id})
	},
}

var gatesRulesCmd = &cobra.Command{
	Use:           "rules <id>",
	Short:         "list gate rules",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("gates.rules", "/console/v1/gates/"+id+"/rules", nil,
			map[string]interface{}{"id": id})
	},
}

var gatesChecksCmd = &cobra.Command{
	Use:           "checks <id>",
	Short:         "fetch gate evaluation checks",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		return fetchOne("gates.checks", "/console/v1/gates/"+id+"/checks", nil,
			map[string]interface{}{"id": id})
	},
}

type gatesPulseFlagsT struct {
	NoCuped    bool
	Confidence int
}

var gatesPulseFlags gatesPulseFlagsT

var gatesPulseCmd = &cobra.Command{
	Use:           "pulse <gate-id> <rule-id>",
	Short:         "fetch gate rule pulse results",
	Args:          exactArgs(2),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		gateID, ruleID := args[0], args[1]
		q := url.Values{}
		q.Set("cuped", strconv.FormatBool(!gatesPulseFlags.NoCuped))
		if gatesPulseFlags.Confidence != 0 {
			q.Set("confidenceIntervalLevel", strconv.Itoa(gatesPulseFlags.Confidence))
		}
		path := "/console/v1/gates/" + gateID + "/rules/" + ruleID + "/pulse_results"
		return fetchOne("gates.pulse", path, q,
			map[string]interface{}{"gate_id": gateID, "rule_id": ruleID})
	},
}

var gatesRefsCmd = &cobra.Command{
	Use:           "refs <id>",
	Short:         "fetch experiment / gate / dynamic config references for a gate",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]
		rc, err := buildContext(map[string]interface{}{"id": id})
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"gates.refs", err, effectiveFormat())
			return errSeeEnvelope()
		}
		base := "/console/v1/gates/" + id
		type result struct {
			key string
			raw json.RawMessage
			err error
		}
		jobs := []struct{ key, path string }{
			{"experiments", base + "/experiment_references"},
			{"gates", base + "/gate_references"},
			{"dynamic_configs", base + "/dynamic_config_references"},
		}
		results := make([]result, len(jobs))
		var wg sync.WaitGroup
		for i, j := range jobs {
			wg.Add(1)
			go func(i int, key, path string) {
				defer wg.Done()
				r, err := rc.client.Get(rc.ctx, path, nil)
				results[i] = result{key: key, err: err}
				if err == nil {
					results[i].raw = r.Data
				}
			}(i, j.key, j.path)
		}
		wg.Wait()

		// Only fail if ALL three subrequests failed.
		allFailed := true
		merged := map[string]interface{}{}
		for _, r := range results {
			if r.err == nil {
				allFailed = false
				merged[r.key] = dataOrEmptyArray(r.raw)
			} else {
				merged[r.key] = json.RawMessage("[]")
			}
		}
		if allFailed {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"gates.refs", results[0].err, rc.format)
			return errSeeEnvelope()
		}
		b, err := json.Marshal(merged)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"gates.refs", err, rc.format)
			return errSeeEnvelope()
		}
		return rc.renderSuccess("gates.refs", json.RawMessage(b), nil)
	},
}

func init() {
	lf := gatesListCmd.Flags()
	lf.StringVar(&gatesListFlags.Type, "type", "", "filter by gate type")
	lf.StringVar(&gatesListFlags.TypeReason, "type-reason", "", "filter by type-reason")
	lf.StringVar(&gatesListFlags.Tags, "tags", "", "filter by tags")
	lf.StringVar(&gatesListFlags.IDType, "id-type", "", "filter by id type")
	lf.BoolVar(&gatesListFlags.IncludeArchived, "include-archived", false, "include archived gates")

	pf := gatesPulseCmd.Flags()
	pf.BoolVar(&gatesPulseFlags.NoCuped, "no-cuped", false, "disable CUPED adjustment")
	pf.IntVar(&gatesPulseFlags.Confidence, "confidence", 95, "confidence interval percentage")

	gatesCmd.AddCommand(
		gatesListCmd,
		gatesGetCmd,
		gatesRulesCmd,
		gatesChecksCmd,
		gatesPulseCmd,
		gatesRefsCmd,
	)
	rootCmd.AddCommand(gatesCmd)
}
