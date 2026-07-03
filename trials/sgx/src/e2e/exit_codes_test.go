package sgxtest

// exit_codes_test.go — sgx-functional-011/012/013.
// the three exit-code semantic-mismatch intents from derive:
//   011: unknown-command → exit 3 (cobra arg parser; sgx's mapping)
//   012: missing/invalid auth credentials → exit 2 + requires_auth(api_key_header)
//   013: generic api/network error → exit 1
//
// 012 is the auth-error test: scaffolds requires_auth(api_key_header) by
// running with no credentials and asserting exit 2, error envelope on
// stdout, hint on stderr (the split-stream pattern from spec.md patterns).

import (
	"net/http"
	"testing"
)

// Test_sgx_functional_011_unknown_command_exits_3 — operator: exits_with(3).
// sgx's mapping uses 3 for cobra arg-parse failures; an unknown subcommand
// routes through that path.
func Test_sgx_functional_011_unknown_command_exits_3(t *testing.T) {
	got := run(t, []string{"this-is-not-a-real-command"}, nil, nil)
	assertExit(t, got, 3)
	// cobra typically writes its "unknown command" message to stderr —
	// this is the writes_to(stderr) half: human diagnostics on stderr,
	// not stdout.
	assertStderrContains(t, got, "unknown command")
}

// Test_sgx_functional_012_missing_auth_exits_2 — operators:
// exits_with(2), requires_auth(api_key_header).
//
// scaffolds the requires_auth(scheme) pattern from skills/test-gen.md:
//  1. run without credentials → assert unauthorized signal (exit 2 per sgx)
//  2. run with valid credentials → assert success
//  3. run with invalid credentials → assert distinct error from no-creds
//
// also scaffolds the split-stream `writes_to` pattern the spec implies:
// the error envelope must be on stdout with status_code:401 (or 403); the
// human Error/Hint lines must be on stderr. composes:
// exits_with(2) + requires_auth + writes_to(stdout for envelope, stderr for hint).
func Test_sgx_functional_012_missing_auth_exits_2(t *testing.T) {
	// 1. no credentials at all — the upstream API returns 401, sgx's
	// APIError.ExitCode() maps 401 → 2.
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("STATSIG-API-KEY") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"unauthorized"}`))
			return
		}
		if r.Header.Get("STATSIG-API-KEY") == "bad-key" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"forbidden"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[]}`))
	})

	_, cfgEnv := withTempConfigDir(t)
	noAuthEnv := map[string]string{}
	for k, v := range cfgEnv {
		noAuthEnv[k] = v
	}
	noAuthEnv["SGX_BASE_URL"] = srv.URL

	got := run(t, []string{"experiments", "list"}, noAuthEnv, nil)
	assertExit(t, got, 2)

	// writes_to(stdout) for the error envelope: ok=false, status_code=401.
	env := assertErrorEnvelope(t, got)
	if sc, _ := env["status_code"].(float64); int(sc) != 401 {
		t.Errorf("expected status_code=401 in error envelope, got %v", env["status_code"])
	}

	// writes_to(stderr) for the human hint: per spec patterns, on 401 the
	// hint points at credential sources. assert at least the word "key" or
	// "credential" appears on stderr.
	stderr := string(got.stderr)
	if !containsAny(stderr, "credential", "STATSIG_API_KEY", "api key", "API key", "Hint") {
		t.Errorf("expected a credential hint on stderr (writes_to(stderr) for hint), stderr:\n%s", stderr)
	}

	// 2. valid credentials → success path.
	validEnv := map[string]string{
		"STATSIG_API_KEY": "valid-key",
		"SGX_BASE_URL":    srv.URL,
	}
	for k, v := range cfgEnv {
		validEnv[k] = v
	}
	gotOK := run(t, []string{"experiments", "list"}, validEnv, nil)
	assertExit(t, gotOK, 0)

	// 3. invalid credentials → distinct error (403 → exit 2, but
	// status_code=403 in envelope, distinguishable from the 401 above).
	badEnv := map[string]string{
		"STATSIG_API_KEY": "bad-key",
		"SGX_BASE_URL":    srv.URL,
	}
	for k, v := range cfgEnv {
		badEnv[k] = v
	}
	gotBad := run(t, []string{"experiments", "list"}, badEnv, nil)
	assertExit(t, gotBad, 2)
	envBad := assertErrorEnvelope(t, gotBad)
	if sc, _ := envBad["status_code"].(float64); int(sc) != 403 {
		t.Errorf("invalid-creds: expected status_code=403 (distinct from 401), got %v", envBad["status_code"])
	}
}

// Test_sgx_functional_013_api_error_exits_1 — operator: exits_with(1).
// generic non-auth, non-404 api errors (e.g. 5xx) map to exit 1 per sgx.
func Test_sgx_functional_013_api_error_exits_1(t *testing.T) {
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"internal error"}`))
	})

	_, cfgEnv := withTempConfigDir(t)
	env := map[string]string{
		"STATSIG_API_KEY": "valid-key",
		"SGX_BASE_URL":    srv.URL,
	}
	for k, v := range cfgEnv {
		env[k] = v
	}

	got := run(t, []string{"experiments", "list"}, env, nil)
	assertExit(t, got, 1)
	// scaffolds the writes_to discipline: machine error envelope on stdout,
	// human Error: line on stderr — both must be present per spec patterns.
	envObj := assertErrorEnvelope(t, got)
	if sc, _ := envObj["status_code"].(float64); int(sc) != 500 {
		t.Errorf("expected status_code=500 in envelope, got %v", envObj["status_code"])
	}
	assertStderrContains(t, got, "Error")
}

// containsAny is a small helper for the "any-of" hint match in 012.
func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) > 0 && contains(s, sub) {
			return true
		}
	}
	return false
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
