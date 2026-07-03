package main

import (
	"encoding/json"
	"net/url"
	"os"
	"sort"
	"strconv"

	"github.com/spf13/cobra"
)

var eventsCmd = &cobra.Command{
	Use:           "events",
	Short:         "inspect statsig events",
	SilenceErrors: true,
	SilenceUsage:  true,
}

type eventsListFlagsT struct {
	Since string
	Until string
	Limit int
}

var eventsListFlags eventsListFlagsT

var eventsListCmd = &cobra.Command{
	Use:           "list",
	Short:         "list recent events (single page, default limit 50)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		rc, err := buildContext(nil)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"events.list", err, effectiveFormat())
			return errSeeEnvelope()
		}
		q := url.Values{}
		limit := eventsListFlags.Limit
		if limit <= 0 {
			limit = 50
		}
		q.Set("limit", strconv.Itoa(limit))
		// events list does NOT auto-paginate — always a single GET.
		r, err := rc.client.Get(rc.ctx, "/console/v1/events", q)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"events.list", err, rc.format)
			return errSeeEnvelope()
		}
		filtered := applyEventDateFilter(r.Data, eventsListFlags.Since, eventsListFlags.Until)
		return rc.renderSuccess("events.list", rawOrNil(filtered), rawOrNil(r.Pagination))
	},
}

// applyEventDateFilter keeps events whose `date` is within [since, until]
// (YYYY-MM-DD inclusive). Events missing a date pass the filter. When both
// bounds are empty, data is returned untouched.
func applyEventDateFilter(data json.RawMessage, since, until string) json.RawMessage {
	if since == "" && until == "" {
		return data
	}
	var rows []map[string]interface{}
	if err := json.Unmarshal(data, &rows); err != nil {
		return data
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, row := range rows {
		d, _ := row["date"].(string)
		if d != "" {
			if since != "" && d < since {
				continue
			}
			if until != "" && d > until {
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

var eventsGetCmd = &cobra.Command{
	Use:           "get <name>",
	Short:         "fetch a single event by name",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		return fetchOne("events.get", "/console/v1/events/"+name, nil,
			map[string]interface{}{"name": name})
	},
}

var eventsMetricsCmd = &cobra.Command{
	Use:           "metrics <name>",
	Short:         "fetch metrics tied to an event",
	Args:          exactArgs(1),
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		return fetchOne("events.metrics", "/console/v1/events/"+name+"/metrics", nil,
			map[string]interface{}{"name": name})
	},
}

var eventsCatalogCmd = &cobra.Command{
	Use:           "catalog",
	Short:         "derived: group events by name with total counts",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		rc, err := buildContext(nil)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"events.catalog", err, effectiveFormat())
			return errSeeEnvelope()
		}
		// auto-paginated fetch of all events, limit=100.
		q := url.Values{}
		q.Set("limit", "100")
		r, err := rc.client.GetAll(rc.ctx, "/console/v1/events", q)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"events.catalog", err, rc.format)
			return errSeeEnvelope()
		}
		catalog := buildCatalog(r.Data)
		b, err := json.Marshal(catalog)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"events.catalog", err, rc.format)
			return errSeeEnvelope()
		}
		return rc.renderSuccess("events.catalog", json.RawMessage(b), nil)
	},
}

// catalogEntry is one grouped-by-name row in the events catalog.
type catalogEntry struct {
	Name       string                   `json:"name"`
	TotalCount int64                    `json:"total_count"`
	Entries    []map[string]interface{} `json:"entries"`
}

// buildCatalog groups events by name, sums each name's `count`, and sorts
// the result by total_count descending.
func buildCatalog(data json.RawMessage) []catalogEntry {
	var rows []map[string]interface{}
	if err := json.Unmarshal(data, &rows); err != nil {
		return []catalogEntry{}
	}
	byName := map[string]*catalogEntry{}
	var order []string
	for _, row := range rows {
		name, _ := row["name"].(string)
		if _, ok := byName[name]; !ok {
			byName[name] = &catalogEntry{Name: name, Entries: []map[string]interface{}{}}
			order = append(order, name)
		}
		e := byName[name]
		e.Entries = append(e.Entries, row)
		switch c := row["count"].(type) {
		case float64:
			e.TotalCount += int64(c)
		case json.Number:
			if n, err := c.Int64(); err == nil {
				e.TotalCount += n
			}
		}
	}
	out := make([]catalogEntry, 0, len(order))
	for _, n := range order {
		out = append(out, *byName[n])
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].TotalCount > out[j].TotalCount
	})
	return out
}

func init() {
	lf := eventsListCmd.Flags()
	lf.StringVar(&eventsListFlags.Since, "since", "", "client-side YYYY-MM-DD floor")
	lf.StringVar(&eventsListFlags.Until, "until", "", "client-side YYYY-MM-DD ceiling")
	lf.IntVar(&eventsListFlags.Limit, "limit", 50, "max events to fetch (default 50)")

	eventsCmd.AddCommand(eventsListCmd, eventsGetCmd, eventsMetricsCmd, eventsCatalogCmd)
	rootCmd.AddCommand(eventsCmd)
}
