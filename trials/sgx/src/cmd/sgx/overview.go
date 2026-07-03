package main

import (
	"encoding/json"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/spf13/cobra"
)

type overviewFlagsT struct {
	Full        bool
	Concurrency int
	Experiments string
}

var overviewFlags overviewFlagsT

var overviewCmd = &cobra.Command{
	Use:           "overview",
	Short:         "aggregated project dashboard (depth-1 top-level)",
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		rc, err := buildContext(nil)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"overview", err, effectiveFormat())
			return errSeeEnvelope()
		}
		merged, err := overviewFetch(rc)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"overview", err, rc.format)
			return errSeeEnvelope()
		}
		b, err := json.Marshal(merged)
		if err != nil {
			exitOverride = emitCommandError(os.Stdout, os.Stderr,
				"overview", err, rc.format)
			return errSeeEnvelope()
		}
		return rc.renderSuccess("overview", json.RawMessage(b), nil)
	},
}

// overviewFetch fans out the project-dashboard subrequests in parallel.
// The alerts endpoint is non-fatal (may not exist on every project — it
// becomes []). Active experiments are then enriched with pulse results for
// up to 10 of them (all with --full), bounded by --concurrency.
func overviewFetch(rc *runContext) (map[string]interface{}, error) {
	var (
		wg sync.WaitGroup
		mu sync.Mutex
	)
	sections := map[string]json.RawMessage{}
	fatalErr := error(nil)

	fetch := func(key, path string, query url.Values, fatal bool, fallback string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := rc.client.Get(rc.ctx, path, query)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if fatal && fatalErr == nil {
					fatalErr = err
				}
				sections[key] = json.RawMessage(fallback)
				return
			}
			sections[key] = rawOrNull(r.Data)
		}()
	}

	activeQ := url.Values{}
	activeQ.Set("status", "active")
	setupQ := url.Values{}
	setupQ.Set("status", "setup")

	fetch("active_experiments", "/console/v1/experiments", activeQ, true, "[]")
	fetch("setup_experiments", "/console/v1/experiments", setupQ, false, "[]")
	fetch("gates", "/console/v1/gates", nil, false, "[]")
	fetch("holdouts", "/console/v1/holdouts", nil, false, "[]")
	fetch("exposure_counts", "/console/v1/exposure_count", nil, false, "null")
	fetch("alerts", "/console/v1/alerts", nil, false, "[]") // non-fatal

	wg.Wait()
	if fatalErr != nil {
		return nil, fatalErr
	}

	activeExps := toRows(sections["active_experiments"])
	setupExps := toRows(sections["setup_experiments"])
	gates := toRows(sections["gates"])
	holdouts := toRows(sections["holdouts"])
	alerts := toRows(sections["alerts"])

	// Enrich active experiments with pulse, bounded by --concurrency.
	limit := 10
	if overviewFlags.Full {
		limit = len(activeExps)
	}
	if limit > len(activeExps) {
		limit = len(activeExps)
	}
	concurrency := overviewFlags.Concurrency
	if concurrency <= 0 {
		concurrency = 5
	}
	sem := make(chan struct{}, concurrency)
	var pwg sync.WaitGroup
	var pmu sync.Mutex
	for i := 0; i < limit; i++ {
		id, _ := activeExps[i]["id"].(string)
		if id == "" {
			continue
		}
		pwg.Add(1)
		sem <- struct{}{}
		go func(idx int, expID string) {
			defer pwg.Done()
			defer func() { <-sem }()
			q := pulseQuery(true, false, 95, "", "", "")
			r, err := rc.client.Get(rc.ctx, "/console/v1/experiments/"+expID+"/pulse_results", q)
			if err == nil {
				pmu.Lock()
				activeExps[idx]["pulse"] = json.RawMessage(rawOrNull(r.Data))
				pmu.Unlock()
			}
		}(i, id)
	}
	pwg.Wait()

	staleGates := countStaleGates(gates)

	out := map[string]interface{}{
		"generated_at":    time.Now().UTC().Format(time.RFC3339),
		"experiments":     activeExps,
		"gates":           gates,
		"stale_gates":     staleGates,
		"holdouts":        holdouts,
		"exposure_counts": rawOrNull(sections["exposure_counts"]),
		"alerts":          alerts,
		"project_summary": map[string]interface{}{
			"active_experiments": len(activeExps),
			"setup_experiments":  len(setupExps),
			"total_gates":        len(gates),
			"stale_gates":        staleGates,
			"active_holdouts":    len(holdouts),
			"active_alerts":      len(alerts),
		},
	}
	return out, nil
}

// toRows decodes a json array into a slice of maps; returns an empty slice
// when the payload is absent or not an array.
func toRows(raw json.RawMessage) []map[string]interface{} {
	if len(raw) == 0 {
		return []map[string]interface{}{}
	}
	var rows []map[string]interface{}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return []map[string]interface{}{}
	}
	return rows
}

// countStaleGates counts gates flagged stale (best-effort across common
// field spellings the api uses).
func countStaleGates(gates []map[string]interface{}) int {
	n := 0
	for _, g := range gates {
		if b, ok := g["isStale"].(bool); ok && b {
			n++
			continue
		}
		if b, ok := g["stale"].(bool); ok && b {
			n++
		}
	}
	return n
}

func init() {
	f := overviewCmd.Flags()
	f.BoolVar(&overviewFlags.Full, "full", false, "include all active experiments instead of capping at 10")
	f.IntVar(&overviewFlags.Concurrency, "concurrency", 5, "parallel fetch concurrency")
	f.StringVar(&overviewFlags.Experiments, "experiments", "", "comma-separated experiment ids to focus on")
	rootCmd.AddCommand(overviewCmd)
}
