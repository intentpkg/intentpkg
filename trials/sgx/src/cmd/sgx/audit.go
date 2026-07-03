package main

import (
	"encoding/json"
	"net/url"
	"os"
	"sort"

	"github.com/spf13/cobra"
)

type auditFlagsT struct {
	Action    string
	StartDate string
	EndDate   string
	Sort      string
	Order     string
	Summary   bool
}

var auditFlags auditFlagsT

var auditCmd = &cobra.Command{
	Use:           "audit",
	Short:         "fetch audit logs (depth-1 top-level; --summary derives per-day breakdown)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		rc, err := buildContext(nil)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"audit", err, effectiveFormat())
			return errSeeEnvelope()
		}
		q := url.Values{}
		setIfNonEmpty(q, "action", auditFlags.Action)
		setIfNonEmpty(q, "startDate", auditFlags.StartDate)
		setIfNonEmpty(q, "endDate", auditFlags.EndDate)
		setIfNonEmpty(q, "sort", auditFlags.Sort)
		setIfNonEmpty(q, "order", auditFlags.Order)

		command := "audit"
		if auditFlags.Summary {
			command = "audit.summary"
		}

		var r = func() (interface{}, interface{}, error) {
			if auditFlags.Summary {
				resp, err := rc.client.GetAll(rc.ctx, "/console/v1/audit_logs", q)
				if err != nil {
					return nil, nil, err
				}
				summary := summarizeAudit(resp.Data)
				b, mErr := json.Marshal(summary)
				if mErr != nil {
					return nil, nil, mErr
				}
				return json.RawMessage(b), nil, nil
			}
			resp, err := getPaged(rc, "/console/v1/audit_logs", q)
			if err != nil {
				return nil, nil, err
			}
			return rawOrNil(resp.Data), rawOrNil(resp.Pagination), nil
		}

		data, pagination, err := r()
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				command, err, rc.format)
			return errSeeEnvelope()
		}
		return rc.renderSuccess(command, data, pagination)
	},
}

// auditDayBreakdown is the per-day rollup in the --summary view.
type auditDayBreakdown struct {
	Date     string         `json:"date"`
	Total    int            `json:"total"`
	ByUser   map[string]int `json:"by_user"`
	ByAction map[string]int `json:"by_action"`
}

// summarizeAudit rolls the raw audit log array into a per-day, per-user,
// per-action breakdown sorted by date descending.
func summarizeAudit(data json.RawMessage) []auditDayBreakdown {
	var rows []map[string]interface{}
	if err := json.Unmarshal(data, &rows); err != nil {
		return []auditDayBreakdown{}
	}
	byDate := map[string]*auditDayBreakdown{}
	for _, row := range rows {
		date := auditDateOf(row)
		user := firstString(row, "userName", "userEmail", "actorName", "actorEmail")
		action := firstString(row, "action", "actionType", "type")
		b, ok := byDate[date]
		if !ok {
			b = &auditDayBreakdown{
				Date:     date,
				ByUser:   map[string]int{},
				ByAction: map[string]int{},
			}
			byDate[date] = b
		}
		b.Total++
		if user != "" {
			b.ByUser[user]++
		}
		if action != "" {
			b.ByAction[action]++
		}
	}
	out := make([]auditDayBreakdown, 0, len(byDate))
	for _, b := range byDate {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Date > out[j].Date // descending
	})
	return out
}

// auditDateOf extracts a YYYY-MM-DD date for an audit row: prefers a
// `date` field, else takes the first 10 chars of a timestamp field.
func auditDateOf(row map[string]interface{}) string {
	if d, ok := row["date"].(string); ok && d != "" {
		if len(d) >= 10 {
			return d[:10]
		}
		return d
	}
	for _, k := range []string{"time", "timestamp", "createdTime"} {
		if v, ok := row[k].(string); ok && len(v) >= 10 {
			return v[:10]
		}
	}
	return "unknown"
}

// firstString returns the first non-empty string value among keys.
func firstString(row map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := row[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func init() {
	f := auditCmd.Flags()
	f.StringVar(&auditFlags.Action, "action", "", "filter by action")
	f.StringVar(&auditFlags.StartDate, "start-date", "", "YYYY-MM-DD")
	f.StringVar(&auditFlags.EndDate, "end-date", "", "YYYY-MM-DD")
	f.StringVar(&auditFlags.Sort, "sort", "", "sort field")
	f.StringVar(&auditFlags.Order, "order", "", "sort order: asc | desc")
	f.BoolVar(&auditFlags.Summary, "summary", false, "derive a per-day, per-user, per-action breakdown")
	rootCmd.AddCommand(auditCmd)
}
