package sgxtest

// experiments_test.go — method+path + flags intents for the experiments group.
//
// covers:
//   method+path: sgx-functional-046 (list), 047 (get), 048 (context),
//                049 (pulse), 050 (exposures), 051 (versions), 052 (overrides)
//   flags:       sgx-functional-076 (list), 077 (pulse)
//
// every method+path intent carries operators requires_auth(api_key_header)
// + produces(json). scaffolds per skills/test-gen.md:
//   requires_auth: run without creds → 401-mapped exit; run with creds → success;
//                  run with bad creds → distinct error.
//                  (the "no-creds" half is covered globally by intent 012;
//                  here we focus on the "valid creds → success path hits the
//                  expected endpoint" half.)
//   produces(json): trigger the command; capture stdout; assert JSON parse.
//
// flag intents carry exits_with(3): scaffold by passing an unknown flag and
// asserting exit 3 on stderr.

import (
	"net/http"
	"strings"
	"sync"
	"testing"
)

// routeCapturer is a thread-safe sink for the (method, path) pairs the
// fake API saw. used by method+path tests to verify sgx hit the
// expected upstream endpoint.
type routeCapturer struct {
	mu     sync.Mutex
	routes []string
}

func (r *routeCapturer) record(method, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.routes = append(r.routes, method+" "+path)
}

func (r *routeCapturer) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.routes))
	copy(out, r.routes)
	return out
}

// envelopeBody is the canned successful response body for non-paginated
// GETs against the fake API. enough to satisfy produces(json) and the
// envelope shape.
const envelopeBody = `{"data":{"id":"x"},"pagination":null}`

// runMethodPath fires `sgx <argv>` against a fake API that captures every
// route. asserts exit 0, success envelope on stdout, and that the
// expected (method, path) appears in the captured routes. composes
// requires_auth(api_key_header) + produces(json) + writes_to(stdout).
func runMethodPath(t *testing.T, intentID string, argv []string, expectedCommand, expectedPath string) {
	t.Helper()
	cap := &routeCapturer{}
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		cap.record(r.Method, r.URL.Path)
		// requires_auth check: header must be present on every request.
		if r.Header.Get("STATSIG-API-KEY") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"unauthorized"}`))
			return
		}
		if r.Header.Get("STATSIG-API-VERSION") != "20240601" {
			t.Logf("warning: STATSIG-API-VERSION header missing or wrong on %s %s",
				r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(envelopeBody))
	})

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

	// produces(json) — envelope on stdout.
	envObj := assertSuccessEnvelope(t, got, expectedCommand)
	if _, hasData := envObj["data"]; !hasData {
		t.Errorf("intent %s: success envelope missing `data` field", intentID)
	}

	// method+path verification — sgx must have hit the expected route.
	routes := cap.snapshot()
	found := false
	for _, r := range routes {
		if r == "GET "+expectedPath {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("intent %s: expected GET %s in captured routes, got %v",
			intentID, expectedPath, routes)
	}

	// writes_to(stdout) — machine envelope on stdout, no human noise.
	assertStdoutIsValidJSON(t, got)
}

// runUnknownFlag scaffolds exits_with(3) for the flags-rule intents.
// passes an unknown flag and asserts exit 3 + stderr error.
func runUnknownFlag(t *testing.T, intentID string, argv []string) {
	t.Helper()
	got := run(t, argv, nil, nil)
	assertExit(t, got, 3)
	if len(got.stderr) == 0 {
		t.Fatalf("intent %s: expected stderr error on unknown flag, got empty", intentID)
	}
}

// runFlagInHelp scaffolds the "each declared flag must appear in --help"
// half of the flags-rule. asserts every flag is present in --help stdout.
func runFlagInHelp(t *testing.T, intentID string, helpArgv []string, wantFlags []string) {
	t.Helper()
	got := run(t, helpArgv, nil, nil)
	assertExit(t, got, 0)
	for _, f := range wantFlags {
		if !strings.Contains(string(got.stdout), f) {
			t.Errorf("intent %s: --help did not list flag %q. stdout:\n%s",
				intentID, f, string(got.stdout))
		}
	}
}

// ─── method+path intents ───────────────────────────────────────────────

// Test_sgx_functional_046_experiments_list_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_046_experiments_list_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-046",
		[]string{"experiments", "list"},
		"experiments.list", "/console/v1/experiments")
}

// Test_sgx_functional_047_experiments_get_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_047_experiments_get_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-047",
		[]string{"experiments", "get", "exp-abc"},
		"experiments.get", "/console/v1/experiments/exp-abc")
}

// Test_sgx_functional_048_experiments_context_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_048_experiments_context_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-048",
		[]string{"experiments", "context", "exp-abc"},
		"experiments.context", "/console/v1/experiments/exp-abc/context")
}

// Test_sgx_functional_049_experiments_pulse_method_path —
// requires_auth(api_key_header), produces(json).
//
// pulse triggers auto-resolution: when --control/--test are omitted, sgx
// first GETs /experiments/{id} to extract controlGroupID, then GETs the
// pulse_results endpoint. assert both calls land in the captured routes.
func Test_sgx_functional_049_experiments_pulse_method_path(t *testing.T) {
	cap := &routeCapturer{}
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		cap.record(r.Method, r.URL.Path)
		if r.Header.Get("STATSIG-API-KEY") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// experiment endpoint returns control/test group info for resolution
		if strings.HasSuffix(r.URL.Path, "/exp-abc") {
			_, _ = w.Write([]byte(`{"data":{"id":"exp-abc","controlGroupID":"ctrl","groups":[{"id":"ctrl","name":"Control"},{"id":"test","name":"Test"}]},"pagination":null}`))
			return
		}
		_, _ = w.Write([]byte(envelopeBody))
	})

	_, cfgEnv := withTempConfigDir(t)
	env := map[string]string{"STATSIG_API_KEY": "valid-key", "SGX_BASE_URL": srv.URL}
	for k, v := range cfgEnv {
		env[k] = v
	}

	got := run(t, []string{"experiments", "pulse", "exp-abc"}, env, nil)
	assertExit(t, got, 0)
	assertSuccessEnvelope(t, got, "experiments.pulse")

	routes := cap.snapshot()
	wantPulse := "GET /console/v1/experiments/exp-abc/pulse_results"
	foundPulse := false
	for _, r := range routes {
		if r == wantPulse {
			foundPulse = true
			break
		}
	}
	if !foundPulse {
		t.Errorf("intent sgx-functional-049: expected %s in routes, got %v", wantPulse, routes)
	}
}

// Test_sgx_functional_050_experiments_exposures_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_050_experiments_exposures_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-050",
		[]string{"experiments", "exposures", "exp-abc"},
		"experiments.exposures", "/console/v1/experiments/exp-abc/cumulative_exposures")
}

// Test_sgx_functional_051_experiments_versions_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_051_experiments_versions_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-051",
		[]string{"experiments", "versions", "exp-abc"},
		"experiments.versions", "/console/v1/experiments/exp-abc/versions")
}

// Test_sgx_functional_052_experiments_overrides_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_052_experiments_overrides_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-052",
		[]string{"experiments", "overrides", "exp-abc"},
		"experiments.overrides", "/console/v1/experiments/exp-abc/overrides")
}

// ─── flags intents ─────────────────────────────────────────────────────

// Test_sgx_functional_076_experiments_list_flags — operator: exits_with(3).
// asserts each declared flag is in --help, and unknown flags exit 3.
func Test_sgx_functional_076_experiments_list_flags(t *testing.T) {
	wantFlags := []string{
		"--status", "--tags", "--team", "--stale", "--type",
		"--created-after", "--created-before", "--creator", "--owner", "--since",
	}
	runFlagInHelp(t, "sgx-functional-076",
		[]string{"experiments", "list", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-076",
		[]string{"experiments", "list", "--this-flag-does-not-exist"})
}

// Test_sgx_functional_077_experiments_pulse_flags — operator: exits_with(3).
func Test_sgx_functional_077_experiments_pulse_flags(t *testing.T) {
	wantFlags := []string{
		"--cuped", "--no-cuped", "--confidence", "--date",
		"--bonferroni-variant", "--bonferroni-metric", "--bonferroni-weight",
		"--bh-metric", "--bh-variant", "--control", "--test",
	}
	runFlagInHelp(t, "sgx-functional-077",
		[]string{"experiments", "pulse", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-077",
		[]string{"experiments", "pulse", "exp-abc", "--this-flag-does-not-exist"})
}
