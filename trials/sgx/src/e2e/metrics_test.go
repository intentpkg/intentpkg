package sgxtest

// metrics_test.go — method+path + flags intents for the metrics group.
//
// covers method+path: sgx-functional-058 (list), 059 (get with `::`),
// 060 (value with `?id=` query-param divergence), 061 (values),
// 062 (experiments), 063 (sql), 064 (sources).
//
// covers flags: sgx-functional-080 (list), 081 (value), 082 (values).
//
// every method+path intent carries requires_auth(api_key_header) +
// produces(json). special cases:
//   - 059 / 062 / 063 — `::` in id must NOT be url-encoded; assert
//     literal `::` in the captured path (per patterns "colon-bearing
//     metric ids").
//   - 060 — uses `?id=<...>` query param against /console/v1/metrics
//     (NOT `/console/v1/metrics/{id}`); assert path is the base and
//     id is in the query string.

import (
	"net/http"
	"strings"
	"testing"
)

// Test_sgx_functional_058_metrics_list_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_058_metrics_list_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-058",
		[]string{"metrics", "list"},
		"metrics.list", "/console/v1/metrics/list")
}

// Test_sgx_functional_059_metrics_get_method_path —
// requires_auth(api_key_header), produces(json).
// special: `::` in id must NOT be url-encoded.
func Test_sgx_functional_059_metrics_get_method_path(t *testing.T) {
	cap := &routeCapturer{}
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		cap.record(r.Method, r.URL.Path)
		if r.Header.Get("STATSIG-API-KEY") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(envelopeBody))
	})

	_, cfgEnv := withTempConfigDir(t)
	env := map[string]string{"STATSIG_API_KEY": "valid-key", "SGX_BASE_URL": srv.URL}
	for k, v := range cfgEnv {
		env[k] = v
	}

	metricID := "add_to_cart::event_count"
	got := run(t, []string{"metrics", "get", metricID}, env, nil)
	assertExit(t, got, 0)
	assertSuccessEnvelope(t, got, "metrics.get")

	// the literal `::` must appear in the path — not %3A%3A.
	wantPath := "/console/v1/metrics/add_to_cart::event_count"
	found := false
	for _, r := range cap.snapshot() {
		if r == "GET "+wantPath {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("intent sgx-functional-059: expected literal `::` in path %q, captured routes: %v",
			wantPath, cap.snapshot())
	}
	// negative check — the encoded form must NOT appear.
	for _, r := range cap.snapshot() {
		if strings.Contains(r, "%3A%3A") {
			t.Errorf("intent sgx-functional-059: `::` was url-encoded, found %s", r)
		}
	}
}

// Test_sgx_functional_060_metrics_value_method_path —
// requires_auth(api_key_header), produces(json).
// DIVERGENT: id goes as ?id=<...> query param against `/console/v1/metrics`,
// NOT as path param `/console/v1/metrics/{id}`.
func Test_sgx_functional_060_metrics_value_method_path(t *testing.T) {
	cap := &routeCapturer{}
	var capturedQuery string
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		cap.record(r.Method, r.URL.Path)
		if r.URL.RawQuery != "" {
			capturedQuery = r.URL.RawQuery
		}
		if r.Header.Get("STATSIG-API-KEY") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(envelopeBody))
	})

	_, cfgEnv := withTempConfigDir(t)
	env := map[string]string{"STATSIG_API_KEY": "valid-key", "SGX_BASE_URL": srv.URL}
	for k, v := range cfgEnv {
		env[k] = v
	}

	metricID := "add_to_cart::event_count"
	got := run(t, []string{"metrics", "value", metricID}, env, nil)
	assertExit(t, got, 0)
	assertSuccessEnvelope(t, got, "metrics.value")

	// path must be the base /console/v1/metrics, NOT /console/v1/metrics/{id}.
	for _, r := range cap.snapshot() {
		if strings.HasPrefix(r, "GET /console/v1/metrics/") {
			t.Errorf("intent sgx-functional-060: metrics value used path-param, expected query-param. captured: %s", r)
		}
	}
	if !strings.Contains(capturedQuery, "id=") {
		t.Errorf("intent sgx-functional-060: expected ?id= query param, got query %q", capturedQuery)
	}
}

// Test_sgx_functional_061_metrics_values_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_061_metrics_values_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-061",
		[]string{"metrics", "values"},
		"metrics.values", "/console/v1/metrics/values")
}

// Test_sgx_functional_062_metrics_experiments_method_path —
// requires_auth(api_key_header), produces(json).
// same `::` literal-path-param handling as 059.
func Test_sgx_functional_062_metrics_experiments_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-062",
		[]string{"metrics", "experiments", "add_to_cart::event_count"},
		"metrics.experiments",
		"/console/v1/metrics/add_to_cart::event_count/experiments")
}

// Test_sgx_functional_063_metrics_sql_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_063_metrics_sql_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-063",
		[]string{"metrics", "sql", "add_to_cart::event_count"},
		"metrics.sql",
		"/console/v1/metrics/add_to_cart::event_count/sql")
}

// Test_sgx_functional_064_metrics_sources_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_064_metrics_sources_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-064",
		[]string{"metrics", "sources"},
		"metrics.sources", "/console/v1/metrics/metric_source/list")
}

// ─── flags intents ─────────────────────────────────────────────────────

// Test_sgx_functional_080_metrics_list_flags — operator: exits_with(3).
func Test_sgx_functional_080_metrics_list_flags(t *testing.T) {
	wantFlags := []string{"--tags", "--show-hidden"}
	runFlagInHelp(t, "sgx-functional-080",
		[]string{"metrics", "list", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-080",
		[]string{"metrics", "list", "--this-flag-does-not-exist"})
}

// Test_sgx_functional_081_metrics_value_flags — operator: exits_with(3).
func Test_sgx_functional_081_metrics_value_flags(t *testing.T) {
	wantFlags := []string{"--date"}
	runFlagInHelp(t, "sgx-functional-081",
		[]string{"metrics", "value", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-081",
		[]string{"metrics", "value", "id", "--this-flag-does-not-exist"})
}

// Test_sgx_functional_082_metrics_values_flags — operator: exits_with(3).
func Test_sgx_functional_082_metrics_values_flags(t *testing.T) {
	wantFlags := []string{"--date", "--name", "--type"}
	runFlagInHelp(t, "sgx-functional-082",
		[]string{"metrics", "values", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-082",
		[]string{"metrics", "values", "--this-flag-does-not-exist"})
}
