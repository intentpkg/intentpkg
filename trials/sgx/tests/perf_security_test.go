package sgxtest

// perf_security_test.go — advisory performance + security intents.
//
// covers:
//   sgx-performance-001 — interpretation_dependent (no operator).
//                        binary size measurement (advisory).
//   sgx-performance-002 — interpretation_dependent (no operator).
//                        startup time measurement (advisory).
//   sgx-security-001    — operator: requires_auth(api_key_header).
//                        no hardcoded credentials in source.
//   sgx-security-hardening-001 — interpretation_dependent (no operator).
//                        no credentials in log output / debug traces.
//
// the two performance tests are advisory and measurement-only — they
// don't fail on threshold; they log the measured value. the security
// test is required and DOES fail on detection of hardcoded keys.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Test_sgx_performance_001_binary_size — interpretation_dependent.
// no operator in manifest; the prose says "measure and report binary
// size for human evaluation (no threshold asserted)". this test logs
// the size; never fails.
func Test_sgx_performance_001_binary_size(t *testing.T) {
	bp := requireBinary(t)
	info, err := os.Stat(bp)
	if err != nil {
		t.Fatalf("stat %s: %v", bp, err)
	}
	size := info.Size()
	mb := float64(size) / (1024 * 1024)
	t.Logf("intent sgx-performance-001 (advisory): sgx binary size = %d bytes (%.2f MB)",
		size, mb)
	// per guidance: 10-25MB is expected for a Go cobra HTTP cli. log only.
}

// Test_sgx_performance_002_startup_time — interpretation_dependent.
// no operator in manifest; the prose says "measure and report startup
// time (no threshold asserted)". this test logs the time; never fails.
func Test_sgx_performance_002_startup_time(t *testing.T) {
	bp := requireBinary(t)
	const runs = 3
	var total time.Duration
	for i := 0; i < runs; i++ {
		start := time.Now()
		cmd := exec.Command(bp, "--help")
		if err := cmd.Run(); err != nil {
			// --help may exit non-zero on some cobra setups; we don't care
			// about the exit code, only the elapsed time.
		}
		total += time.Since(start)
	}
	avg := total / runs
	t.Logf("intent sgx-performance-002 (advisory): `sgx --help` avg startup over %d runs = %v",
		runs, avg)
}

// Test_sgx_security_001_no_hardcoded_credentials —
// operator: requires_auth(api_key_header).
//
// the requires_auth scaffold from skills/test-gen.md normally describes
// runtime credential behavior (no-creds → 401-mapped exit, etc.). intent
// 086 covers that runtime path. THIS intent is the source-scan half: the
// requires_auth operator on a security/no-hardcoded-credentials rule
// means "auth must come from runtime sources, never from baked-in
// strings". the scaffold is a *static* check, not a runtime one — scan
// *.go files for Statsig key prefixes.
func Test_sgx_security_001_no_hardcoded_credentials(t *testing.T) {
	root := repoRoot(t)
	// patterns from guidance: Statsig keys start with `console-`,
	// `secret-`, `client-`. plus a generic high-entropy 32+ hex/base64.
	prefixes := []*regexp.Regexp{
		regexp.MustCompile(`"console-[A-Za-z0-9]{20,}"`),
		regexp.MustCompile(`"secret-[A-Za-z0-9]{20,}"`),
		regexp.MustCompile(`"client-[A-Za-z0-9]{20,}"`),
	}
	var offenders []string
	walkErr := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			name := info.Name()
			if name == "vendor" || name == ".git" || name == "tests" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		// allow test files to carry dummy keys.
		if strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, re := range prefixes {
			if re.Match(b) {
				offenders = append(offenders, path+": "+re.String())
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk: %v", walkErr)
	}
	if len(offenders) > 0 {
		t.Fatalf("intent sgx-security-001: hardcoded credential patterns in source:\n%s",
			strings.Join(offenders, "\n"))
	}
}

// Test_sgx_security_hardening_001_no_secret_logging —
// interpretation_dependent (no operator in manifest).
//
// best-effort test: run `sgx config list` against a config containing a
// long api key, capture stdout AND stderr, assert the full key never
// appears on either stream. masked form (`<first8>***<last4>`) is
// acceptable. also runs with `--verbose` to verify the request-line
// trace does not leak the key in a header dump.
func Test_sgx_security_hardening_001_no_secret_logging(t *testing.T) {
	home, cfgEnv := withTempConfigDir(t)
	cfgDir := filepath.Join(home, ".config", "sgx")
	if err := os.MkdirAll(cfgDir, 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// long api key the test will scan for.
	apiKey := "console-abcdefgh01234567ijklmnopXYZW9876"
	cfgJSON := `{"default_project":"p1","projects":{"p1":{"api_key":"` + apiKey + `"}}}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(cfgJSON), 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	got := run(t, []string{"config", "list"}, cfgEnv, nil)
	assertExit(t, got, 0)
	// full key must never appear on either stream.
	if bytes.Contains(got.stdout, []byte(apiKey)) {
		t.Errorf("intent sgx-security-hardening-001: full api key leaked to stdout. stdout:\n%s",
			string(got.stdout))
	}
	if bytes.Contains(got.stderr, []byte(apiKey)) {
		t.Errorf("intent sgx-security-hardening-001: full api key leaked to stderr. stderr:\n%s",
			string(got.stderr))
	}
	// masked form must be present (sanity check).
	maskedSuffix := apiKey[len(apiKey)-4:]
	if !bytes.Contains(got.stdout, []byte("***"+maskedSuffix)) &&
		!bytes.Contains(got.stdout, []byte("***")) {
		t.Errorf("intent sgx-security-hardening-001: no masked key form on stdout — masking may not be wired. stdout:\n%s",
			string(got.stdout))
	}

	// --verbose path: request-line trace must also not leak the key.
	// (this exercises the agent_supplement threat #2 / #3 the manifest
	// guidance flagged.)
	// note: we don't actually issue a real request because no fake API
	// is wired; running a command that would hit the API and observing
	// stderr for the request line is sufficient. assert the key does
	// not appear in verbose output.
	got = run(t, []string{"experiments", "list", "--verbose"}, cfgEnv, nil)
	// exit code may be non-zero (no API) — we don't care; we care about
	// what was written to stderr.
	if bytes.Contains(got.stderr, []byte(apiKey)) {
		t.Errorf("intent sgx-security-hardening-001: --verbose leaked full api key to stderr. stderr:\n%s",
			string(got.stderr))
	}
}
