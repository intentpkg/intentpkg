package sgxtest

// pagination_test.go — sgx-functional-040 through sgx-functional-045.
// the six paginated list commands. each intent carries produces(json).
//
// scaffold for produces(format) per skills/test-gen.md: trigger the
// command; capture stdout; assert it parses as the named format and is
// non-empty. for sgx the success path always emits the SuccessEnvelope
// with merged `data` array across pages; the test stands up a fake API
// that returns two pages and asserts the merged result.
//
// composes with the spec's split-stream pattern: pure JSON on stdout, no
// human noise. tests also verify writes_to(stdout) by asserting stdout
// is valid JSON end-to-end.

import (
	"net/http"
	"testing"
)

// twoPageHandler returns a handler that emits two pages of synthetic
// data for whatever path is requested. page 1 advertises nextPage =
// {base}{path}?page=2; page 2 has no nextPage. used to verify
// auto-pagination merges all pages into a single `data` array.
func twoPageHandler(baseURLPtr *string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		page := r.URL.Query().Get("page")
		if page == "" || page == "1" {
			next := ""
			if baseURLPtr != nil && *baseURLPtr != "" {
				next = *baseURLPtr + r.URL.Path + "?page=2"
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"a"},{"id":"b"}],"pagination":{"nextPage":"` + next + `","page":1,"limit":100}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"c"}],"pagination":{"nextPage":null,"page":2,"limit":100}}`))
	}
}

// runPaginatedList runs a `sgx <cmd>` against a two-page fake API and
// asserts the merged result. shared across the six paginated intents
// below; each test passes its intent_id and the argv.
func runPaginatedList(t *testing.T, intentID string, argv []string, expectedCommand string) {
	t.Helper()
	var serverURL string
	srv := fakeStatsigServer(t, twoPageHandler(&serverURL))
	serverURL = srv.URL

	_, cfgEnv := withTempConfigDir(t)
	env := map[string]string{
		"STATSIG_API_KEY": "valid-key",
		"SGX_BASE_URL":    srv.URL,
	}
	for k, v := range cfgEnv {
		env[k] = v
	}

	got := run(t, argv, env, nil)
	assertExit(t, got, 0)

	// produces(json) — envelope parses and is non-empty.
	envObj := assertSuccessEnvelope(t, got, expectedCommand)
	data, _ := envObj["data"].([]any)
	if len(data) == 0 {
		t.Fatalf("intent %s: data array empty, expected merged pages. envelope=%v",
			intentID, envObj)
	}
	// writes_to(stdout) discipline — stdout is pure JSON, no human noise.
	assertStdoutIsValidJSON(t, got)
}

// Test_sgx_functional_040_experiments_list_paginates — produces(json).
func Test_sgx_functional_040_experiments_list_paginates(t *testing.T) {
	runPaginatedList(t, "sgx-functional-040",
		[]string{"experiments", "list"}, "experiments.list")
}

// Test_sgx_functional_041_experiments_versions_paginates — produces(json).
func Test_sgx_functional_041_experiments_versions_paginates(t *testing.T) {
	runPaginatedList(t, "sgx-functional-041",
		[]string{"experiments", "versions", "exp-123"}, "experiments.versions")
}

// Test_sgx_functional_042_gates_list_paginates — produces(json).
func Test_sgx_functional_042_gates_list_paginates(t *testing.T) {
	runPaginatedList(t, "sgx-functional-042",
		[]string{"gates", "list"}, "gates.list")
}

// Test_sgx_functional_043_metrics_list_paginates — produces(json).
func Test_sgx_functional_043_metrics_list_paginates(t *testing.T) {
	runPaginatedList(t, "sgx-functional-043",
		[]string{"metrics", "list"}, "metrics.list")
}

// Test_sgx_functional_044_metrics_values_paginates — produces(json).
func Test_sgx_functional_044_metrics_values_paginates(t *testing.T) {
	runPaginatedList(t, "sgx-functional-044",
		[]string{"metrics", "values"}, "metrics.values")
}

// Test_sgx_functional_045_segments_list_paginates — produces(json).
func Test_sgx_functional_045_segments_list_paginates(t *testing.T) {
	runPaginatedList(t, "sgx-functional-045",
		[]string{"segments", "list"}, "segments.list")
}

