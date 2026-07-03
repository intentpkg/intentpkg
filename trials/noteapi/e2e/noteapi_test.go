// Package noteapi_e2e holds the FROZEN behavioral test suite for the noteapi
// service. Written by test-gen from intents.yaml; the contract generate must
// satisfy. This is the SERVICE-domain trial: its reason for existing is to
// exercise responds_with(status) across the full range a real service returns
// (200/201/400/401/409/422/404), plus requires_auth, produces(json), and
// times_out_in on health. Each test name encodes its intent_id. One canonical
// in-module test tree (run by `go test ./e2e/...`); it boots the real binary
// as a subprocess and drives it over HTTP.
package noteapi_e2e

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var baseURL string // set by TestMain once the server prints LISTENING <addr>

// TestMain builds the binary (structural-001), starts it (structural-002),
// waits for its LISTENING line, runs the suite, then tears it down.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "noteapibin")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	bin := filepath.Join(dir, "noteapi")

	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		println("build failed:", string(out))
		os.Exit(1)
	}

	srv := exec.Command(bin)
	srv.Env = append(os.Environ(), "PORT=0") // 0 => the server picks a free port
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

func assertStatus(t *testing.T, r resp, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("status = %d, want %d (body=%q)", r.status, want, string(r.body))
	}
}

func assertJSON(t *testing.T, r resp) map[string]any {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal(r.body, &obj); err != nil {
		t.Fatalf("produces(json): body is not a JSON object: %v (%q)", err, string(r.body))
	}
	return obj
}

// register + login a fresh user, returning its bearer token.
func freshUser(t *testing.T, name string) string {
	t.Helper()
	assertStatus(t, do(t, "POST", "/register", "", map[string]string{"username": name, "password": "pw-" + name}), 201)
	r := do(t, "POST", "/login", "", map[string]string{"username": name, "password": "pw-" + name})
	assertStatus(t, r, 200)
	tok, _ := assertJSON(t, r)["token"].(string)
	if tok == "" {
		t.Fatalf("login returned no token: %q", string(r.body))
	}
	return tok
}

// --- noteapi-functional-001 : GET /health -> 200 json, fast (times_out_in) ---
func Test_noteapi_functional_001_health(t *testing.T) {
	start := time.Now()
	r := do(t, "GET", "/health", "", nil)
	elapsed := time.Since(start)
	assertStatus(t, r, 200)
	obj := assertJSON(t, r)
	if obj["status"] != "ok" {
		t.Fatalf("health status = %v, want ok", obj["status"])
	}
	if elapsed > 2*time.Second {
		t.Fatalf("times_out_in: /health took %v, want < 2s", elapsed)
	}
}

// --- noteapi-functional-002 : POST /register valid -> 201 ---
func Test_noteapi_functional_002_register_created(t *testing.T) {
	r := do(t, "POST", "/register", "", map[string]string{"username": "alice", "password": "secret"})
	assertStatus(t, r, 201)
	assertJSON(t, r)
}

// --- noteapi-functional-003 : POST /register empty field -> 400 ---
func Test_noteapi_functional_003_register_validates_body(t *testing.T) {
	assertStatus(t, do(t, "POST", "/register", "", map[string]string{"username": "", "password": "x"}), 400)
	assertStatus(t, do(t, "POST", "/register", "", map[string]string{"username": "noPass"}), 400)
}

// --- noteapi-functional-004 : POST /register duplicate -> 409, idempotent ---
func Test_noteapi_functional_004_register_duplicate_409(t *testing.T) {
	u := map[string]string{"username": "bob", "password": "pw"}
	assertStatus(t, do(t, "POST", "/register", "", u), 201)
	dup := do(t, "POST", "/register", "", u)
	assertStatus(t, dup, 409)
	// is_idempotent: the duplicate did not create a second usable account state —
	// logging in still works with the original password exactly once-established.
	assertStatus(t, do(t, "POST", "/login", "", u), 200)
	// the 409 error must not echo the stored password
	if strings.Contains(string(dup.body), "pw") {
		t.Fatalf("duplicate error leaked the password: %q", string(dup.body))
	}
}

// --- noteapi-functional-005 : POST /login valid -> 200 {token} ---
func Test_noteapi_functional_005_login_ok(t *testing.T) {
	assertStatus(t, do(t, "POST", "/register", "", map[string]string{"username": "carol", "password": "pw"}), 201)
	r := do(t, "POST", "/login", "", map[string]string{"username": "carol", "password": "pw"})
	assertStatus(t, r, 200)
	if tok, _ := assertJSON(t, r)["token"].(string); tok == "" {
		t.Fatalf("login returned no token: %q", string(r.body))
	}
}

// --- noteapi-functional-006 : POST /login bad creds -> 401, empty -> 400 ---
func Test_noteapi_functional_006_login_rejects(t *testing.T) {
	assertStatus(t, do(t, "POST", "/register", "", map[string]string{"username": "dave", "password": "right"}), 201)
	assertStatus(t, do(t, "POST", "/login", "", map[string]string{"username": "dave", "password": "wrong"}), 401)
	assertStatus(t, do(t, "POST", "/login", "", map[string]string{"username": "ghost", "password": "x"}), 401)
	assertStatus(t, do(t, "POST", "/login", "", map[string]string{"username": "dave"}), 400)
}

// --- noteapi-functional-007 : GET /notes requires auth -> 401 / 200 array ---
func Test_noteapi_functional_007_notes_list_auth(t *testing.T) {
	// no token -> 401
	assertStatus(t, do(t, "GET", "/notes", "", nil), 401)
	// bad token -> 401
	assertStatus(t, do(t, "GET", "/notes", "not-a-real-token", nil), 401)
	// valid token -> 200, JSON array
	tok := freshUser(t, "erin")
	r := do(t, "GET", "/notes", tok, nil)
	assertStatus(t, r, 200)
	var arr []any
	if err := json.Unmarshal(r.body, &arr); err != nil {
		t.Fatalf("produces(json): /notes did not return a JSON array: %v (%q)", err, string(r.body))
	}
}

// --- noteapi-functional-008 : POST /notes auth + body validation ---
func Test_noteapi_functional_008_notes_create(t *testing.T) {
	// no token -> 401
	assertStatus(t, do(t, "POST", "/notes", "", map[string]string{"text": "hi"}), 401)
	tok := freshUser(t, "frank")
	// empty text -> 422
	assertStatus(t, do(t, "POST", "/notes", tok, map[string]string{"text": ""}), 422)
	assertStatus(t, do(t, "POST", "/notes", tok, map[string]string{}), 422)
	// valid -> 201 with {id,text}, then it shows up in the list
	created := do(t, "POST", "/notes", tok, map[string]string{"text": "remember the milk"})
	assertStatus(t, created, 201)
	obj := assertJSON(t, created)
	if obj["text"] != "remember the milk" {
		t.Fatalf("created note text = %v", obj["text"])
	}
	if _, ok := obj["id"]; !ok {
		t.Fatalf("created note missing id: %q", string(created.body))
	}
	list := do(t, "GET", "/notes", tok, nil)
	assertStatus(t, list, 200)
	if !strings.Contains(string(list.body), "remember the milk") {
		t.Fatalf("created note not in list: %q", string(list.body))
	}
	// isolation: a different user does not see frank's note
	other := freshUser(t, "grace")
	ol := do(t, "GET", "/notes", other, nil)
	assertStatus(t, ol, 200)
	if strings.Contains(string(ol.body), "remember the milk") {
		t.Fatalf("note leaked across users: %q", string(ol.body))
	}
}

// --- noteapi-functional (unknown route) : -> 404 ---
func Test_noteapi_functional_unknown_route_404(t *testing.T) {
	assertStatus(t, do(t, "GET", "/nope", "", nil), 404)
}

// --- noteapi-security-001 : no response leaks token or password ---
func Test_noteapi_security_001_no_secret_leak(t *testing.T) {
	const pw = "PW-sentinel-7Q"
	assertStatus(t, do(t, "POST", "/register", "", map[string]string{"username": "heidi", "password": pw}), 201)
	login := do(t, "POST", "/login", "", map[string]string{"username": "heidi", "password": pw})
	assertStatus(t, login, 200)
	tok, _ := assertJSON(t, login)["token"].(string)

	// no body across these paths may contain the password
	for _, r := range []resp{
		login,
		do(t, "GET", "/notes", tok, nil),
		do(t, "POST", "/notes", tok, map[string]string{"text": "x"}),
		do(t, "POST", "/login", "", map[string]string{"username": "heidi", "password": "wrong"}),
	} {
		if bytes.Contains(r.body, []byte(pw)) {
			t.Fatalf("a response leaked the password: %q", string(r.body))
		}
	}
	// the token must not be echoed back in note responses
	if bytes.Contains(do(t, "GET", "/notes", tok, nil).body, []byte(tok)) {
		t.Fatalf("a response echoed the bearer token")
	}
}
