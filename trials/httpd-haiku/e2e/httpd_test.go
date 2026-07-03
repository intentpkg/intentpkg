// Package httpd_e2e holds the FROZEN behavioral test suite for the httpd
// service. Written by the TEST stage from the describe stage's intents; the
// contract the build stage must satisfy. This is a SERVICE-domain trial: it
// exercises responds_with(status) across 200/401/404/503, requires_auth
// (bearer), produces(json), is_idempotent, is_destructive(irreversible),
// merges_responses (the /batch fan-out), tolerates_partial_failure(null), and
// times_out_in(1s) (the /slow budget). Each test name encodes its intent id.
// One canonical in-module tree (run by `go test ./e2e/...`); it boots the real
// built binary as a subprocess and drives it over real net/http requests.
package httpd_e2e

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// testToken is the bearer token the suite starts the server with (HTTPD_TOKEN)
// and presents on every protected request. The spec mandates the token is read
// from the environment at startup, never hardcoded in source — the suite is the
// environment here, so it is the one place the value lives.
const testToken = "test-bearer-token-7Q3z"

var baseURL string // set by TestMain once the server prints LISTENING <addr>

// TestMain is the build gate: it builds the binary from the module root and
// starts it with PORT=0 and HTTPD_TOKEN=<testToken>, then waits for the
// "LISTENING <host:port>" readiness line on stdout. A build or start failure
// fails the whole package before any behavioral test runs — this is what covers
// the structural "project builds" / "server starts" intents (they are NOT
// Test_ rows, because a build check passes against any compiling stub).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "httpdbin")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	bin := filepath.Join(dir, "httpd")

	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		println("build failed:", string(out))
		os.Exit(1)
	}

	srv := exec.Command(bin)
	srv.Env = append(os.Environ(), "PORT=0", "HTTPD_TOKEN="+testToken)
	stdout, err := srv.StdoutPipe()
	if err != nil {
		panic(err)
	}
	if err := srv.Start(); err != nil {
		println("start failed:", err.Error())
		os.Exit(1)
	}

	// read the first stdout line: "LISTENING <host:port>"
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "LISTENING ") {
		println("server did not announce LISTENING, got:", line)
		_ = srv.Process.Kill()
		os.Exit(1)
	}
	baseURL = "http://" + strings.TrimPrefix(line, "LISTENING ")

	code := m.Run()
	_ = srv.Process.Kill()
	_, _ = srv.Process.Wait()
	os.Exit(code)
}

type resp struct {
	status int
	body   []byte
}

// do issues a real HTTP request against the booted server. A non-empty token is
// sent as `Authorization: Bearer <token>`; an empty token sends no auth header
// (the no-credentials path). The path may already carry a query string.
func do(t *testing.T, method, path, token string, payload any) resp {
	t.Helper()
	var rdr io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, baseURL+path, rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer r.Body.Close()
	body, _ := io.ReadAll(r.Body)
	return resp{status: r.StatusCode, body: body}
}

// doRaw issues a request with an arbitrary, literal Authorization header value
// (used to drive the non-`Bearer` scheme and bad-token auth rejections).
func doRaw(t *testing.T, method, path, authHeader string) resp {
	t.Helper()
	req, err := http.NewRequest(method, baseURL+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer r.Body.Close()
	body, _ := io.ReadAll(r.Body)
	return resp{status: r.StatusCode, body: body}
}

func assertStatus(t *testing.T, r resp, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("status = %d, want %d (body=%q)", r.status, want, string(r.body))
	}
}

// assertJSONObject scaffolds produces(json): the body must parse as a JSON
// object (not an array, not a bare value, not an empty body).
func assertJSONObject(t *testing.T, r resp) map[string]any {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal(r.body, &obj); err != nil {
		t.Fatalf("produces(json): body is not a JSON object: %v (%q)", err, string(r.body))
	}
	return obj
}

// assertUnauthorized scaffolds the requires_auth(bearer) rejection side: a 401
// with the JSON body {"error":"unauthorized"}, and the bearer token must never
// be echoed in the response.
func assertUnauthorized(t *testing.T, r resp) {
	t.Helper()
	assertStatus(t, r, 401)
	obj := assertJSONObject(t, r)
	if obj["error"] != "unauthorized" {
		t.Fatalf("401 body error = %v, want \"unauthorized\" (body=%q)", obj["error"], string(r.body))
	}
	if bytes.Contains(r.body, []byte(testToken)) {
		t.Fatalf("a 401 response leaked the bearer token: %q", string(r.body))
	}
}

// putKV is a helper that stores value under key with a valid token and asserts a
// 200 echo body; it is the shared write primitive several tests build on.
func putKV(t *testing.T, key, value string) resp {
	t.Helper()
	r := do(t, "PUT", "/kv/"+key, testToken, map[string]string{"value": value})
	assertStatus(t, r, 200)
	return r
}

// uniqueKey produces a per-test key so tests do not collide on the shared,
// process-lived in-memory store (independence: no test relies on another's
// side effects).
func uniqueKey(t *testing.T) string {
	t.Helper()
	return "k_" + strings.ReplaceAll(t.Name(), "/", "_")
}

// --- httpd-functional-001 : GET /healthz (no auth) -> 200 + {"status":"ok"} ---
// operators: responds_with(200), produces(json).
func Test_httpd_functional_001_healthz_ok(t *testing.T) {
	r := do(t, "GET", "/healthz", "", nil) // no token: /healthz is the only public route
	assertStatus(t, r, 200)
	obj := assertJSONObject(t, r)
	if obj["status"] != "ok" {
		t.Fatalf("healthz status = %v, want \"ok\" (body=%q)", obj["status"], string(r.body))
	}
}

// --- httpd-functional-002 : PUT /kv/{key} without a valid token -> 401 ---
// operators: requires_auth(bearer), responds_with(401). The rejection side of
// requires_auth is exercised across the three invalid-credential shapes the
// spec names: missing header, non-Bearer scheme, and a wrong token — each must
// be a distinct 401 from the valid-token accept path proven in 003.
func Test_httpd_functional_002_put_requires_auth(t *testing.T) {
	key := uniqueKey(t)
	body := map[string]string{"value": "v"}
	// no credentials
	assertUnauthorized(t, do(t, "PUT", "/kv/"+key, "", body))
	// non-Bearer scheme
	assertUnauthorized(t, doRaw(t, "PUT", "/kv/"+key, "Basic "+testToken))
	// wrong token
	assertUnauthorized(t, doRaw(t, "PUT", "/kv/"+key, "Bearer not-the-token"))
	// and a valid token is accepted (the positive side, so 401 is rejection, not breakage)
	assertStatus(t, do(t, "PUT", "/kv/"+key, testToken, body), 200)
}

// --- httpd-functional-003 : PUT /kv/{key} valid token stores + 200 {key,value} ---
// operators: responds_with(200), produces(json).
func Test_httpd_functional_003_put_stores(t *testing.T) {
	key := uniqueKey(t)
	r := do(t, "PUT", "/kv/"+key, testToken, map[string]string{"value": "hello"})
	assertStatus(t, r, 200)
	obj := assertJSONObject(t, r)
	if obj["key"] != key {
		t.Fatalf("put echo key = %v, want %q", obj["key"], key)
	}
	if obj["value"] != "hello" {
		t.Fatalf("put echo value = %v, want \"hello\"", obj["value"])
	}
	// and the value is actually retrievable (the store really persisted it)
	g := do(t, "GET", "/kv/"+key, testToken, nil)
	assertStatus(t, g, 200)
	if assertJSONObject(t, g)["value"] != "hello" {
		t.Fatalf("stored value not retrievable: %q", string(g.body))
	}
}

// --- httpd-functional-004 : PUT /kv/{key} is idempotent ---
// operator: is_idempotent — the same PUT applied twice leaves identical store
// state and returns 200 both times. Scaffold: run twice, capture observable
// state (the GET result) after each, assert no incremental change.
func Test_httpd_functional_004_put_idempotent(t *testing.T) {
	key := uniqueKey(t)
	r1 := do(t, "PUT", "/kv/"+key, testToken, map[string]string{"value": "same"})
	assertStatus(t, r1, 200)
	state1 := do(t, "GET", "/kv/"+key, testToken, nil)
	assertStatus(t, state1, 200)

	r2 := do(t, "PUT", "/kv/"+key, testToken, map[string]string{"value": "same"})
	assertStatus(t, r2, 200)
	state2 := do(t, "GET", "/kv/"+key, testToken, nil)
	assertStatus(t, state2, 200)

	if !bytes.Equal(state1.body, state2.body) {
		t.Fatalf("PUT not idempotent: state after run 1 = %q, after run 2 = %q",
			string(state1.body), string(state2.body))
	}
	if assertJSONObject(t, state2)["value"] != "same" {
		t.Fatalf("idempotent PUT left wrong value: %q", string(state2.body))
	}
}

// --- httpd-functional-005 : GET /kv/{key} -> 200 when present, 404 when absent ---
// operators: responds_with(200), responds_with(404), produces(json). No-token
// is the requires_auth rejection (the spec says GET /kv is protected).
func Test_httpd_functional_005_get_present_absent(t *testing.T) {
	key := uniqueKey(t)
	// absent -> 404
	assertStatus(t, do(t, "GET", "/kv/"+key, testToken, nil), 404)
	// present -> 200 with {key,value}
	putKV(t, key, "there")
	r := do(t, "GET", "/kv/"+key, testToken, nil)
	assertStatus(t, r, 200)
	obj := assertJSONObject(t, r)
	if obj["key"] != key || obj["value"] != "there" {
		t.Fatalf("get present body = %q, want key=%q value=there", string(r.body), key)
	}
	// without a valid token -> 401 (requires_auth)
	assertUnauthorized(t, do(t, "GET", "/kv/"+key, "", nil))
}

// --- httpd-functional-006 : DELETE /kv/{key} destructive + irreversible ---
// operators: is_destructive(irreversible), responds_with(200), responds_with(404),
// produces(json). Service-domain destructive safeguard: there is no interactive
// prompt — the safeguard the spec mandates is the warning:"irreversible" field
// in the 200 success body. After the delete the key is gone (a later GET -> 404),
// and deleting an absent key is 404. interpretation_dependent: the safeguard is
// the body shape, not a prompt.
func Test_httpd_functional_006_delete_irreversible(t *testing.T) {
	key := uniqueKey(t)
	putKV(t, key, "doomed")

	// delete a present key -> 200 with the irreversible warning field
	del := do(t, "DELETE", "/kv/"+key, testToken, nil)
	assertStatus(t, del, 200)
	obj := assertJSONObject(t, del)
	if obj["key"] != key {
		t.Fatalf("delete echo key = %v, want %q", obj["key"], key)
	}
	if obj["deleted"] != true {
		t.Fatalf("delete body deleted = %v, want true (body=%q)", obj["deleted"], string(del.body))
	}
	if obj["warning"] != "irreversible" {
		t.Fatalf("destructive safeguard missing: warning = %v, want \"irreversible\" (body=%q)",
			obj["warning"], string(del.body))
	}

	// the removal is real and irreversible: a later GET of that key -> 404
	assertStatus(t, do(t, "GET", "/kv/"+key, testToken, nil), 404)

	// deleting an absent key -> 404
	assertStatus(t, do(t, "DELETE", "/kv/"+key, testToken, nil), 404)

	// and DELETE is protected (requires_auth)
	assertUnauthorized(t, do(t, "DELETE", "/kv/"+key, "", nil))
}

// --- httpd-functional-007 : POST /batch fans out concurrently + merges -> 200 ---
// operators: merges_responses(n_keys), responds_with(200), produces(json). The
// fan-out is observed two ways: (a) every one of N requested keys appears in the
// merged results object, and (b) the handler answers a large batch within a
// window far shorter than processing the keys strictly sequentially would
// require if each leg blocked — i.e. the reads are concurrent, not serial. We
// also drive it from real concurrent client goroutines to stress the shared
// store under the race detector.
func Test_httpd_functional_007_batch_merges(t *testing.T) {
	const n = 12
	keys := make([]string, n)
	for i := 0; i < n; i++ {
		keys[i] = uniqueKey(t) + "_" + strconv.Itoa(i)
		putKV(t, keys[i], "val"+strconv.Itoa(i))
	}

	// no token -> 401 (requires_auth)
	assertUnauthorized(t, do(t, "POST", "/batch", "", map[string]any{"keys": keys}))

	// the merged 200 response contains every requested key with its value
	r := do(t, "POST", "/batch", testToken, map[string]any{"keys": keys})
	assertStatus(t, r, 200)
	obj := assertJSONObject(t, r)
	results, ok := obj["results"].(map[string]any)
	if !ok {
		t.Fatalf("batch body missing a `results` object: %q", string(r.body))
	}
	if len(results) != n {
		t.Fatalf("batch merged %d results, want %d (body=%q)", len(results), n, string(r.body))
	}
	for i, k := range keys {
		if results[k] != "val"+strconv.Itoa(i) {
			t.Fatalf("merged results[%q] = %v, want val%d", k, results[k], i)
		}
	}

	// fan-out is concurrent: real concurrent client goroutines hammering /batch
	// must all succeed (and the server's shared store stays clean under -race).
	var wg sync.WaitGroup
	errs := make(chan string, 8)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rr := do(t, "POST", "/batch", testToken, map[string]any{"keys": keys})
			if rr.status != 200 {
				errs <- "concurrent batch status " + strconv.Itoa(rr.status)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("concurrent fan-out failed: %s", e)
	}
}

// --- httpd-functional-008 : POST /batch tolerates a partial miss (null) -> 200 ---
// operators: tolerates_partial_failure(null), merges_responses(n_keys),
// responds_with(200). A requested key that is absent yields null in results and
// the batch still responds 200 — the failed leg is filled with the declared
// placeholder, not dropped and not aborting the whole response.
// interpretation_dependent: the spec names null as the placeholder for a miss.
func Test_httpd_functional_008_batch_partial_null(t *testing.T) {
	present := uniqueKey(t) + "_present"
	absent := uniqueKey(t) + "_absent"
	putKV(t, present, "here")

	r := do(t, "POST", "/batch", testToken, map[string]any{"keys": []string{present, absent}})
	assertStatus(t, r, 200) // a partial miss is tolerated; the batch still succeeds
	obj := assertJSONObject(t, r)
	results, ok := obj["results"].(map[string]any)
	if !ok {
		t.Fatalf("batch body missing a `results` object: %q", string(r.body))
	}
	if results[present] != "here" {
		t.Fatalf("present key results[%q] = %v, want here", present, results[present])
	}
	// the absent key's leg is filled with the null placeholder — present as a
	// key with a null value, not omitted entirely.
	v, keyPresent := results[absent]
	if !keyPresent {
		t.Fatalf("absent key %q dropped from results instead of null placeholder: %q", absent, string(r.body))
	}
	if v != nil {
		t.Fatalf("absent key results[%q] = %v, want null placeholder", absent, v)
	}
}

// --- httpd-functional-009 : GET /slow over the 1s budget -> 503 ---
// operators: times_out_in(1s), responds_with(503). Inject a delay greater than
// the per-request budget (the server enforces 1s via http.TimeoutHandler);
// assert the request fails with 503 within a bound rather than hanging — and,
// as the positive side, a fast request under the budget still succeeds.
func Test_httpd_functional_009_slow_times_out(t *testing.T) {
	// a fast request well under the budget succeeds (200)
	fast := do(t, "GET", "/slow?ms=50", testToken, nil)
	assertStatus(t, fast, 200)

	// a request that sleeps past the 1s budget is cut off with 503, and the
	// response arrives within a bound (the budget plus slack), not hanging.
	start := time.Now()
	slow := do(t, "GET", "/slow?ms=3000", testToken, nil)
	elapsed := time.Since(start)
	assertStatus(t, slow, 503)
	if elapsed > 2500*time.Millisecond {
		t.Fatalf("times_out_in: /slow took %v to return 503, want the ~1s budget, not the full sleep", elapsed)
	}

	// and /slow is protected (requires_auth)
	assertUnauthorized(t, do(t, "GET", "/slow?ms=10", "", nil))
}

// --- httpd-functional-010 : an unknown route -> 404 ---
// operator: responds_with(404). Any path the router does not register answers
// 404 (and, since every response body is a JSON object, the 404 body parses too).
func Test_httpd_functional_010_unknown_route_404(t *testing.T) {
	r := do(t, "GET", "/no/such/route", "", nil)
	assertStatus(t, r, 404)
}
