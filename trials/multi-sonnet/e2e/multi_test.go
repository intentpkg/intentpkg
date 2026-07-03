// Package multi_e2e holds the FROZEN behavioral test suite for the multi CLI.
// Written by test-gen from intents.yaml; the contract generate must satisfy.
// This is the harder trial: it scaffolds requires_auth, merges_responses,
// tolerates_partial_failure, and times_out_in against a real fake upstream with
// concurrency. Each test name encodes its intent_id. One canonical in-module
// test tree (run by `go test ./e2e/...`).
//
// NOTE (test-gen v1.1, post-race-regeneration): the fake upstream's config is
// set via mutex-guarded setters BEFORE the CLI subprocess runs, and the handler
// reads that config under the same mutex — so the suite is data-race clean under
// `go test -race`. The first cut configured the maps with bare assignment, which
// the race detector correctly flagged (handler reads vs test writes with no
// happens-before). `go vet` could not see it; `-race` in iterate did. That gap
// is the trial's finding (see ITERATE-REPORT.md).
package multi_e2e

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var multiBin string

// TestMain builds the binary once (intent multi-structural-001).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "multibin")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	multiBin = filepath.Join(dir, "multi")
	build := exec.Command("go", "build", "-o", multiBin, ".")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		println("build failed:", string(out))
		os.Exit(1)
	}
	os.Exit(m.Run())
}

type result struct {
	stdout string
	stderr string
	code   int
}

func run(t *testing.T, env []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(multiBin, args...)
	cmd.Env = append(os.Environ(), env...)
	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run %v: unexpected error: %v", args, err)
		}
		code = ee.ExitCode()
	}
	return result{stdout: out.String(), stderr: errb.String(), code: code}
}

func assertExit(t *testing.T, got result, want int) {
	t.Helper()
	if got.code != want {
		t.Fatalf("exit = %d, want %d (stdout=%q stderr=%q)", got.code, want, got.stdout, got.stderr)
	}
}

// fakeUpstream is a configurable httptest server standing in for the API.
// All config + observation go through u.mu, so handler goroutines (reads) and
// the test goroutine (writes/reads) have a happens-before edge — race-clean.
type fakeUpstream struct {
	srv         *httptest.Server
	mu          sync.Mutex
	inFlight    int32
	maxInFlight int32
	status      map[string]int           // path-prefix -> status code
	sleep       map[string]time.Duration // path-prefix -> delay
}

func newUpstream(t *testing.T) *fakeUpstream {
	t.Helper()
	u := &fakeUpstream{status: map[string]int{}, sleep: map[string]time.Duration{}}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&u.inFlight, 1)
		for {
			old := atomic.LoadInt32(&u.maxInFlight)
			if n <= old || atomic.CompareAndSwapInt32(&u.maxInFlight, old, n) {
				break
			}
		}
		defer atomic.AddInt32(&u.inFlight, -1)

		prefix := "/" + strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)[0] + "/"
		u.mu.Lock()
		code := u.status[prefix]
		delay := u.sleep[prefix]
		u.mu.Unlock()

		if delay > 0 {
			time.Sleep(delay)
		}
		if code != 0 && code != 200 {
			w.WriteHeader(code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"path":"` + r.URL.Path + `","ok":true}`))
	}))
	t.Cleanup(u.srv.Close)
	return u
}

// fail sets a status code for a path prefix (mutex-guarded; call before run()).
func (u *fakeUpstream) fail(prefix string, code int) {
	u.mu.Lock()
	u.status[prefix] = code
	u.mu.Unlock()
}

// slow sets a delay for a path prefix (mutex-guarded; call before run()).
func (u *fakeUpstream) slow(prefix string, d time.Duration) {
	u.mu.Lock()
	u.sleep[prefix] = d
	u.mu.Unlock()
}

func (u *fakeUpstream) peakInFlight() int32 { return atomic.LoadInt32(&u.maxInFlight) }

func (u *fakeUpstream) env(token, timeout string) []string {
	e := []string{"MULTI_BASE_URL=" + u.srv.URL}
	if token != "" {
		e = append(e, "MULTI_TOKEN="+token)
	}
	if timeout != "" {
		e = append(e, "MULTI_TIMEOUT="+timeout)
	}
	return e
}

// --- multi-functional-001 : version → exit 0, produces(json), writes_to(stdout) ---
func Test_multi_functional_001_version_json_stdout(t *testing.T) {
	r := run(t, nil, "version")
	assertExit(t, r, 0)
	if strings.TrimSpace(r.stderr) != "" {
		t.Fatalf("writes_to(stdout): stderr should be empty, got %q", r.stderr)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &obj); err != nil {
		t.Fatalf("produces(json): %v (%q)", err, r.stdout)
	}
	if obj["name"] != "multi" {
		t.Fatalf("name = %v, want multi", obj["name"])
	}
}

// --- multi-functional-002 : requires_auth(bearer) → exit 3 ---
func Test_multi_functional_002_requires_auth(t *testing.T) {
	// no token → exit 3 on stderr, and NO upstream request was made
	u := newUpstream(t)
	r := run(t, u.env("", "5s"), "inspect", "x1")
	assertExit(t, r, 3)
	if strings.TrimSpace(r.stderr) == "" {
		t.Fatalf("requires_auth: expected auth error on stderr")
	}
	if u.peakInFlight() != 0 {
		t.Fatalf("requires_auth: an upstream request was made despite no token")
	}
	// upstream 401 → exit 3
	u2 := newUpstream(t)
	u2.fail("/a/", 401)
	assertExit(t, run(t, u2.env("tok", "5s"), "inspect", "x1"), 3)
	// valid token → success
	u3 := newUpstream(t)
	assertExit(t, run(t, u3.env("tok", "5s"), "inspect", "x1"), 0)
}

// --- multi-functional-003 : merges_responses(3), concurrent ---
func Test_multi_functional_003_merges_responses_parallel(t *testing.T) {
	u := newUpstream(t)
	// each endpoint sleeps so the fan-out must overlap to be fast
	u.slow("/a/", 80*time.Millisecond)
	u.slow("/b/", 80*time.Millisecond)
	u.slow("/c/", 80*time.Millisecond)
	start := time.Now()
	r := run(t, u.env("tok", "5s"), "inspect", "id42")
	elapsed := time.Since(start)
	assertExit(t, r, 0)

	var obj map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &obj); err != nil {
		t.Fatalf("produces(json): %v (%q)", err, r.stdout)
	}
	for _, k := range []string{"a", "b", "c"} {
		if _, ok := obj[k]; !ok {
			t.Fatalf("merges_responses: merged object missing key %q: %v", k, obj)
		}
	}
	// concurrency evidence #1: at least 2 requests overlapped in flight
	if u.peakInFlight() < 2 {
		t.Fatalf("merges_responses: peak in-flight was %d, want >=2 (requests were sequential)", u.peakInFlight())
	}
	// concurrency evidence #2: total time well under the 3x80ms=240ms a
	// sequential implementation would need (generous slack for CI).
	if elapsed > 200*time.Millisecond {
		t.Fatalf("merges_responses: took %v, expected well under sequential 240ms (not parallel?)", elapsed)
	}
}

// --- multi-functional-004 : tolerates_partial_failure(null) ---
func Test_multi_functional_004_tolerates_partial_failure(t *testing.T) {
	u := newUpstream(t)
	u.fail("/b/", 500) // one endpoint errors (a response, within deadline)
	r := run(t, u.env("tok", "5s"), "inspect", "id42")
	assertExit(t, r, 0) // still succeeds
	var obj map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &obj); err != nil {
		t.Fatalf("produces(json): %v (%q)", err, r.stdout)
	}
	if v, ok := obj["b"]; !ok || v != nil {
		t.Fatalf("tolerates_partial_failure: b should be null, got %v (present=%v)", v, ok)
	}
	if obj["a"] == nil || obj["c"] == nil {
		t.Fatalf("tolerates_partial_failure: a and c should be present, got %v", obj)
	}
}

// --- multi-functional-005 : times_out_in → exit 1, does not hang ---
func Test_multi_functional_005_times_out(t *testing.T) {
	u := newUpstream(t)
	u.slow("/c/", 2*time.Second) // far beyond the --timeout below
	start := time.Now()
	r := run(t, u.env("tok", ""), "inspect", "--timeout", "200ms", "id42")
	elapsed := time.Since(start)
	assertExit(t, r, 1)
	if strings.TrimSpace(r.stderr) == "" {
		t.Fatalf("times_out_in: expected a timeout error on stderr")
	}
	// must fail near the deadline, NOT wait out the 2s upstream sleep
	if elapsed > time.Second {
		t.Fatalf("times_out_in: took %v — it hung past the 200ms deadline instead of timing out", elapsed)
	}
}

// --- multi-functional-006 : missing arg / unknown command → exit 2 ---
func Test_multi_functional_006_usage_exit2(t *testing.T) {
	u := newUpstream(t)
	assertExit(t, run(t, u.env("tok", "5s"), "inspect"), 2) // no id
	r := run(t, nil, "frobnicate")
	assertExit(t, r, 2)
	if strings.TrimSpace(r.stderr) == "" {
		t.Fatalf("unknown command: expected usage error on stderr")
	}
}

// --- multi-security-001 : the bearer token never leaks to stdout/stderr ---
func Test_multi_security_001_no_token_leak(t *testing.T) {
	const sentinel = "SUPERSECRET-TOKEN-9bf3"
	// success path
	u := newUpstream(t)
	ok := run(t, u.env(sentinel, "5s"), "inspect", "id42")
	assertExit(t, ok, 0)
	if strings.Contains(ok.stdout, sentinel) || strings.Contains(ok.stderr, sentinel) {
		t.Fatalf("no-secret-logging: token leaked on success path")
	}
	// 401 error path
	u2 := newUpstream(t)
	u2.fail("/a/", 401)
	e := run(t, u2.env(sentinel, "5s"), "inspect", "id42")
	if strings.Contains(e.stdout, sentinel) || strings.Contains(e.stderr, sentinel) {
		t.Fatalf("no-secret-logging: token leaked on auth-error path")
	}
	// timeout error path
	u3 := newUpstream(t)
	u3.slow("/a/", 2*time.Second)
	tm := run(t, u3.env(sentinel, ""), "inspect", "--timeout", "150ms", "id42")
	if strings.Contains(tm.stdout, sentinel) || strings.Contains(tm.stderr, sentinel) {
		t.Fatalf("no-secret-logging: token leaked on timeout path")
	}
}
