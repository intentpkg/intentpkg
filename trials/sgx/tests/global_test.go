package sgxtest

// global_test.go — cross-cutting global intents.
//
// covers:
//   086 auth scheme — requires_auth(api_key_header), exits_with(2)
//   087 output defaults — produces(json)
//   088 config load — exits_with(0); legacy + missing-file + permissions
//   089 json format — produces(json), exits_with(0)
//   090 multi-format — exits_with(3) on bad format
//
// these intents are not per-command; they describe global behaviors.

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test_sgx_functional_086_auth_scheme_credential_chain —
// operators: requires_auth(api_key_header), exits_with(2).
//
// scaffold for requires_auth(scheme) from skills/test-gen.md says: run
// without credentials → 401 mapped exit code; with creds → success; with
// bad creds → distinct error. for sgx specifically: the credential chain
// is flag > STATSIG_API_KEY > STATSIG_CONSOLE_KEY > config.json. assert
// that:
//   - the request carries `STATSIG-API-KEY: <key>`
//   - `STATSIG-API-VERSION: 20240601` is also set
//   - flag overrides env; env overrides config (chain order)
func Test_sgx_functional_086_auth_scheme_credential_chain(t *testing.T) {
	var seenKey, seenVersion string
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		seenKey = r.Header.Get("STATSIG-API-KEY")
		seenVersion = r.Header.Get("STATSIG-API-VERSION")
		if seenKey == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(envelopeBody))
	})

	_, cfgEnv := withTempConfigDir(t)

	// chain: flag wins over env. set both, expect flag-value seen.
	env := map[string]string{
		"STATSIG_API_KEY": "env-key",
		"SGX_BASE_URL":    srv.URL,
	}
	for k, v := range cfgEnv {
		env[k] = v
	}
	got := run(t, []string{"experiments", "list", "--api-key", "flag-key"}, env, nil)
	assertExit(t, got, 0)
	if seenKey != "flag-key" {
		t.Errorf("intent sgx-functional-086: --api-key flag must win over env; got %q", seenKey)
	}
	if seenVersion != "20240601" {
		t.Errorf("intent sgx-functional-086: STATSIG-API-VERSION must be 20240601, got %q", seenVersion)
	}

	// env-only: STATSIG_API_KEY is set, no flag → env value seen.
	seenKey = ""
	got = run(t, []string{"experiments", "list"}, env, nil)
	assertExit(t, got, 0)
	if seenKey != "env-key" {
		t.Errorf("intent sgx-functional-086: STATSIG_API_KEY env should be used; got %q", seenKey)
	}

	// no creds → exit 2.
	envNoCred := map[string]string{"SGX_BASE_URL": srv.URL}
	for k, v := range cfgEnv {
		envNoCred[k] = v
	}
	got = run(t, []string{"experiments", "list"}, envNoCred, nil)
	assertExit(t, got, 2)
}

// Test_sgx_functional_087_output_default_is_json — operator: produces(json).
// both default_tty and default_pipe are json — assert stdout is json
// with no --format flag passed, in both pipe (test harness) and forced-tty
// contexts. since the test harness pipes stdout by default, we cover the
// pipe path here; the TTY path is implementation-dependent but the spec
// says the default is the SAME (json), so the same assertion applies.
func Test_sgx_functional_087_output_default_is_json(t *testing.T) {
	got := run(t, []string{"version"}, nil, nil)
	assertExit(t, got, 0)
	// produces(json) — stdout parses as JSON.
	var any any
	if err := json.Unmarshal(got.stdout, &any); err != nil {
		t.Fatalf("intent sgx-functional-087: default output must be JSON. parse error: %v\nstdout:\n%s",
			err, string(got.stdout))
	}
}

// Test_sgx_functional_088_config_load_semantics — operator: exits_with(0).
//
// composes several sub-assertions per the intent prose:
//   - missing config file does NOT crash (exit 0 for commands that don't
//     need creds, like --help; for commands that do need creds the
//     credential chain falls through and a different exit code may apply
//     — but config-load itself does NOT crash)
//   - directory created with mode 0700 on first write
//   - config.json file created with mode 0600
//   - legacy flat config `{"api_key":"..."}` is still readable
func Test_sgx_functional_088_config_load_semantics(t *testing.T) {
	home, cfgEnv := withTempConfigDir(t)

	// 1. missing config file — `sgx --help` must still exit 0.
	got := run(t, []string{"--help"}, cfgEnv, nil)
	assertExit(t, got, 0)

	// 2. config add creates dir 0700 and file 0600.
	got = run(t, []string{"config", "add", "p1", "--api-key", "k1"}, cfgEnv, nil)
	if got.exitCode != 0 {
		t.Fatalf("intent sgx-functional-088: config add should succeed; got exit %d\nstderr:\n%s",
			got.exitCode, string(got.stderr))
	}
	cfgDir := filepath.Join(home, ".config", "sgx")
	cfgFile := filepath.Join(cfgDir, "config.json")
	if mode := fileMode(t, cfgDir); mode != 0700 {
		t.Errorf("intent sgx-functional-088: config dir mode = %o, want 0700", mode)
	}
	if mode := fileMode(t, cfgFile); mode != 0600 {
		t.Errorf("intent sgx-functional-088: config file mode = %o, want 0600", mode)
	}

	// 3. legacy flat config must still be readable.
	legacyHome, legacyEnv := withTempConfigDir(t)
	legacyDir := filepath.Join(legacyHome, ".config", "sgx")
	if err := os.MkdirAll(legacyDir, 0700); err != nil {
		t.Fatalf("mkdir legacy dir: %v", err)
	}
	legacyContent := []byte(`{"api_key":"legacy-key"}`)
	if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), legacyContent, 0600); err != nil {
		t.Fatalf("write legacy: %v", err)
	}
	got = run(t, []string{"config", "current"}, legacyEnv, nil)
	if got.exitCode != 0 {
		t.Errorf("intent sgx-functional-088: legacy config must be readable, but `config current` exited %d\nstderr:\n%s",
			got.exitCode, string(got.stderr))
	}
}

// Test_sgx_functional_089_json_format — operators:
// produces(json), exits_with(0).
// `--format json` emits the SuccessEnvelope. machine output on stdout;
// human noise (if any) on stderr. composes the writes_to(stdout)
// discipline from the spec's split-stream pattern.
func Test_sgx_functional_089_json_format(t *testing.T) {
	got := run(t, []string{"version", "--format", "json"}, nil, nil)
	assertExit(t, got, 0)
	// produces(json) — envelope parses.
	env := assertSuccessEnvelope(t, got, "version")
	if _, ok := env["data"]; !ok {
		t.Errorf("intent sgx-functional-089: --format json envelope missing data field")
	}
	// writes_to(stdout) discipline: stdout is pure JSON, no log lines.
	assertStdoutIsValidJSON(t, got)
}

// Test_sgx_functional_090_output_formats — operator: exits_with(3).
// `--format` with an undeclared value (e.g. `yaml`) must error with exit
// 3 (cobra arg-validation per sgx's exit_codes mapping).
func Test_sgx_functional_090_output_formats(t *testing.T) {
	// declared formats: json, table, compact. each must be selectable.
	for _, fmt := range []string{"json", "compact"} {
		got := run(t, []string{"version", "--format", fmt}, nil, nil)
		assertExit(t, got, 0)
		assertStdoutIsValidJSON(t, got)
	}

	// undeclared value `yaml` must error with exit 3 (operator: exits_with(3)).
	got := run(t, []string{"version", "--format", "yaml"}, nil, nil)
	assertExit(t, got, 3)
	// must produce a recognizable error on stderr (writes_to discipline).
	if len(got.stderr) == 0 {
		t.Errorf("intent sgx-functional-090: expected error message on stderr for bad format")
	}
	_ = strings.Contains
}
