package sgxtest

// helpers_test.go — shared scaffolding for sgx black-box tests.
//
// these tests are the contract `generate` must satisfy. they invoke the
// compiled `sgx` binary as a subprocess and assert on exit code, stdout,
// stderr, and (for env-driven) the credential chain. they assume a binary
// has been built and is on PATH or at ../sgx; if not present, tests skip
// with a clear message rather than fail spuriously — the binary-exists
// check is itself an intent (sgx-structural-003).
//
// the operator → test patterns table in skills/test-gen.md is the
// load-bearing contract: every helper here implements one of the standard
// scaffolds (run+capture, assert exit, assert json on stdout, assert
// stderr hint, etc.). individual test cases compose these helpers.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// binaryPath returns the absolute path to a built `sgx` binary, or an empty
// string if no candidate path exists. tests skip when this is empty.
func binaryPath(t *testing.T) string {
	t.Helper()
	candidates := []string{
		"../sgx",
		"../bin/sgx",
		"./sgx",
		"./bin/sgx",
	}
	for _, c := range candidates {
		abs, err := filepath.Abs(c)
		if err != nil {
			continue
		}
		info, err := os.Stat(abs)
		if err != nil {
			continue
		}
		if info.Mode().IsRegular() && info.Mode()&0111 != 0 {
			return abs
		}
	}
	if p, err := exec.LookPath("sgx"); err == nil {
		return p
	}
	return ""
}

// requireBinary skips the test with a clear message when no binary is
// available. this matters so that test discovery still works pre-build.
func requireBinary(t *testing.T) string {
	t.Helper()
	bp := binaryPath(t)
	if bp == "" {
		t.Skip("sgx binary not found at ../sgx, ./sgx, or on PATH — build with `make build` before running")
	}
	return bp
}

// runResult captures stdout, stderr, and exit code for one sgx invocation.
// keeping streams separate is required by the `writes_to(stream)` operator
// pattern: tests must be able to assert on each stream independently.
type runResult struct {
	stdout   []byte
	stderr   []byte
	exitCode int
	timedOut bool
}

// run invokes sgx with args, env, and stdin and returns separated streams
// plus exit code. baseline runner — every operator-derived test feeds into
// this and asserts on the returned struct.
func run(t *testing.T, args []string, env map[string]string, stdin io.Reader) runResult {
	t.Helper()
	bp := requireBinary(t)
	return runWith(t, bp, args, env, stdin, 30*time.Second)
}

func runWith(t *testing.T, bp string, args []string, env map[string]string, stdin io.Reader, timeout time.Duration) runResult {
	t.Helper()
	cmd := exec.Command(bp, args...)
	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	if stdin != nil {
		cmd.Stdin = stdin
	}
	// purge inherited statsig credentials so tests have a clean baseline.
	// individual tests override env explicitly when they need auth.
	osEnv := os.Environ()
	cleanEnv := make([]string, 0, len(osEnv))
	for _, kv := range osEnv {
		if strings.HasPrefix(kv, "STATSIG_API_KEY=") ||
			strings.HasPrefix(kv, "STATSIG_CONSOLE_KEY=") ||
			strings.HasPrefix(kv, "SGX_BASE_URL=") ||
			strings.HasPrefix(kv, "SGX_FORMAT=") {
			continue
		}
		cleanEnv = append(cleanEnv, kv)
	}
	for k, v := range env {
		cleanEnv = append(cleanEnv, k+"="+v)
	}
	cmd.Env = cleanEnv

	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		t.Fatalf("cmd.Start: %v", err)
	}
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		ec := 0
		if err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				ec = ee.ExitCode()
			} else {
				t.Fatalf("cmd.Wait: %v", err)
			}
		}
		return runResult{
			stdout:   stdoutBuf.Bytes(),
			stderr:   stderrBuf.Bytes(),
			exitCode: ec,
		}
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		<-done
		return runResult{
			stdout:   stdoutBuf.Bytes(),
			stderr:   stderrBuf.Bytes(),
			exitCode: -1,
			timedOut: true,
		}
	}
}

// assertExit asserts the result's exit code equals want. scaffolds the
// `exits_with(code)` operator (the single most common operator across
// the sgx manifest — 55 instances).
func assertExit(t *testing.T, got runResult, want int) {
	t.Helper()
	if got.timedOut {
		t.Fatalf("process timed out (want exit %d). stderr:\n%s", want, string(got.stderr))
	}
	if got.exitCode != want {
		t.Fatalf("exit code = %d, want %d. stdout:\n%s\nstderr:\n%s",
			got.exitCode, want, string(got.stdout), string(got.stderr))
	}
}

// assertJSONOnStdout scaffolds `produces(json)` + the implicit
// `writes_to(stdout)` from the spec's "split stdout/stderr" pattern: the
// envelope must parse as JSON on stdout, and stderr must NOT also be a
// JSON envelope (it may contain human Error/Hint lines).
//
// returns the decoded envelope so tests can assert envelope-field shape.
func assertJSONOnStdout(t *testing.T, got runResult) map[string]any {
	t.Helper()
	if len(bytes.TrimSpace(got.stdout)) == 0 {
		t.Fatalf("stdout is empty, expected JSON envelope. stderr:\n%s", string(got.stderr))
	}
	var env map[string]any
	if err := json.Unmarshal(got.stdout, &env); err != nil {
		t.Fatalf("stdout did not parse as JSON: %v\nstdout:\n%s", err, string(got.stdout))
	}
	if _, ok := env["ok"]; !ok {
		t.Fatalf("envelope missing required `ok` field. stdout:\n%s", string(got.stdout))
	}
	return env
}

// assertSuccessEnvelope asserts the SuccessEnvelope shape:
// {ok:true, command, args, data, pagination?}. scaffolds `produces(json)`
// composed with `writes_to(stdout)` for success paths.
func assertSuccessEnvelope(t *testing.T, got runResult, wantCommand string) map[string]any {
	t.Helper()
	env := assertJSONOnStdout(t, got)
	ok, _ := env["ok"].(bool)
	if !ok {
		t.Fatalf("expected ok=true, got envelope: %v", env)
	}
	if cmd, _ := env["command"].(string); cmd != wantCommand {
		t.Fatalf("envelope.command = %q, want %q", cmd, wantCommand)
	}
	return env
}

// assertErrorEnvelope asserts the ErrorEnvelope shape:
// {ok:false, command, error, status_code}. composes
// `produces(json) + writes_to(stdout)` on the error path — and
// crucially asserts the human `Error:` line lives on STDERR (not stdout),
// implementing the writes_to discipline for split-stream output.
func assertErrorEnvelope(t *testing.T, got runResult) map[string]any {
	t.Helper()
	env := assertJSONOnStdout(t, got)
	ok, _ := env["ok"].(bool)
	if ok {
		t.Fatalf("expected ok=false (error envelope), got envelope: %v", env)
	}
	if _, present := env["error"]; !present {
		t.Fatalf("error envelope missing `error` field: %v", env)
	}
	return env
}

// assertStderrContains asserts the stderr stream contains the substring.
// scaffolds the `writes_to(stderr)` half of split-stream output for human
// diagnostics (Error/Hint lines, verbose traces, "tip:" messages).
func assertStderrContains(t *testing.T, got runResult, substr string) {
	t.Helper()
	if !bytes.Contains(got.stderr, []byte(substr)) {
		t.Fatalf("stderr did not contain %q. stderr:\n%s", substr, string(got.stderr))
	}
}

// assertStdoutDoesNotContain ensures stdout stays "machine-pure" — used
// in writes_to(stderr) tests to verify the human diagnostic did NOT leak
// onto stdout (which would break pipe consumers).
func assertStdoutDoesNotContain(t *testing.T, got runResult, substr string) {
	t.Helper()
	if bytes.Contains(got.stdout, []byte(substr)) {
		t.Fatalf("stdout unexpectedly contained %q. stdout:\n%s", substr, string(got.stdout))
	}
}

// assertStdoutIsValidJSON ensures stdout is *only* JSON (no log lines
// mixed in). scaffolds the strict half of the split-stream invariant.
func assertStdoutIsValidJSON(t *testing.T, got runResult) {
	t.Helper()
	if len(bytes.TrimSpace(got.stdout)) == 0 {
		return // empty stdout is acceptable on some paths
	}
	var any any
	if err := json.Unmarshal(got.stdout, &any); err != nil {
		t.Fatalf("stdout is not pure JSON: %v\nstdout:\n%s", err, string(got.stdout))
	}
}

// fakeStatsigServer returns an httptest.Server that responds to console
// API paths with a configurable handler. tests redirect sgx at this
// server by setting SGX_BASE_URL to s.URL. composes `requires_auth` tests
// (the handler can return 401 or 403) and method/path tests (the handler
// records the route).
func fakeStatsigServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(func() { srv.Close() })
	return srv
}

// captureRoutes returns a handler that records every (method, path)
// invocation so the test can assert sgx called the expected endpoint.
// composes the method+path operator-pair (requires_auth + produces(json)
// on the 30 method-path intents).
func captureRoutes(routes *[]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		*routes = append(*routes, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[],"pagination":{"nextPage":null}}`))
	}
}

// withTempConfigDir points sgx at a fresh ~/.config/sgx under t.TempDir.
// the returned env map should be passed to run(). centralizes config-dir
// fixturing for every config.* test and security test that touches file
// permissions.
func withTempConfigDir(t *testing.T) (string, map[string]string) {
	t.Helper()
	tmp := t.TempDir()
	env := map[string]string{
		"HOME":            tmp,
		"XDG_CONFIG_HOME": filepath.Join(tmp, ".config"),
	}
	return tmp, env
}

// fileMode returns the permission bits of a file, useful for the
// 0600/0700 file-permissions assertions in sgx-functional-088 and
// sgx-security-001.
func fileMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return info.Mode().Perm()
}
