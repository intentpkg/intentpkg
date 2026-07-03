package sgxtest

// holdouts_layers_segments_test.go — method+path + flags intents for
// the three sibling read-only resource groups.
//
// covers method+path:
//   068 holdouts.list (no auto-paginate per spec)
//   069 holdouts.get
//   070 holdouts.pulse
//   071 layers.list (no auto-paginate per spec)
//   072 layers.get
//   073 layers.experiments
//   074 segments.list
//   075 segments.get
//
// covers flags:
//   084 holdouts.pulse — --no-cuped, --confidence
//
// every method+path intent carries requires_auth(api_key_header) +
// produces(json).

import (
	"net/http"
	"sync/atomic"
	"testing"
)

// ─── holdouts ──────────────────────────────────────────────────────────

// Test_sgx_functional_068_holdouts_list_method_path —
// requires_auth(api_key_header), produces(json).
// special: holdouts list does NOT auto-paginate.
func Test_sgx_functional_068_holdouts_list_method_path(t *testing.T) {
	var calls atomic.Int32
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("STATSIG-API-KEY") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// include nextPage to verify sgx does NOT auto-follow.
		_, _ = w.Write([]byte(`{"data":[{"id":"h1"}],"pagination":{"nextPage":"` + r.Host + `/console/v1/holdouts?page=2"}}`))
	})

	_, cfgEnv := withTempConfigDir(t)
	env := map[string]string{"STATSIG_API_KEY": "valid-key", "SGX_BASE_URL": srv.URL}
	for k, v := range cfgEnv {
		env[k] = v
	}

	got := run(t, []string{"holdouts", "list"}, env, nil)
	assertExit(t, got, 0)
	assertSuccessEnvelope(t, got, "holdouts.list")
	if calls.Load() != 1 {
		t.Errorf("intent sgx-functional-068: holdouts list must NOT auto-paginate, got %d calls",
			calls.Load())
	}
}

// Test_sgx_functional_069_holdouts_get_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_069_holdouts_get_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-069",
		[]string{"holdouts", "get", "h-abc"},
		"holdouts.get", "/console/v1/holdouts/h-abc")
}

// Test_sgx_functional_070_holdouts_pulse_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_070_holdouts_pulse_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-070",
		[]string{"holdouts", "pulse", "h-abc"},
		"holdouts.pulse", "/console/v1/holdouts/h-abc/pulse_results")
}

// ─── layers ────────────────────────────────────────────────────────────

// Test_sgx_functional_071_layers_list_method_path —
// requires_auth(api_key_header), produces(json).
// special: layers list does NOT auto-paginate.
func Test_sgx_functional_071_layers_list_method_path(t *testing.T) {
	var calls atomic.Int32
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("STATSIG-API-KEY") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"l1"}],"pagination":{"nextPage":"` + r.Host + `/console/v1/layers?page=2"}}`))
	})

	_, cfgEnv := withTempConfigDir(t)
	env := map[string]string{"STATSIG_API_KEY": "valid-key", "SGX_BASE_URL": srv.URL}
	for k, v := range cfgEnv {
		env[k] = v
	}

	got := run(t, []string{"layers", "list"}, env, nil)
	assertExit(t, got, 0)
	assertSuccessEnvelope(t, got, "layers.list")
	if calls.Load() != 1 {
		t.Errorf("intent sgx-functional-071: layers list must NOT auto-paginate, got %d calls",
			calls.Load())
	}
}

// Test_sgx_functional_072_layers_get_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_072_layers_get_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-072",
		[]string{"layers", "get", "l-abc"},
		"layers.get", "/console/v1/layers/l-abc")
}

// Test_sgx_functional_073_layers_experiments_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_073_layers_experiments_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-073",
		[]string{"layers", "experiments", "l-abc"},
		"layers.experiments", "/console/v1/layers/l-abc/experiments")
}

// ─── segments ──────────────────────────────────────────────────────────

// Test_sgx_functional_074_segments_list_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_074_segments_list_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-074",
		[]string{"segments", "list"},
		"segments.list", "/console/v1/segments")
}

// Test_sgx_functional_075_segments_get_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_075_segments_get_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-075",
		[]string{"segments", "get", "seg-abc"},
		"segments.get", "/console/v1/segments/seg-abc")
}

// ─── flags ─────────────────────────────────────────────────────────────

// Test_sgx_functional_084_holdouts_pulse_flags — operator: exits_with(3).
func Test_sgx_functional_084_holdouts_pulse_flags(t *testing.T) {
	wantFlags := []string{"--no-cuped", "--confidence"}
	runFlagInHelp(t, "sgx-functional-084",
		[]string{"holdouts", "pulse", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-084",
		[]string{"holdouts", "pulse", "h", "--this-flag-does-not-exist"})
}
