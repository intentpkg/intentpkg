// Package counter_e2e is the FROZEN test oracle for the counter service.
// Authored by the test-author model (Opus, LLM-A). The code-author model
// (Haiku, LLM-B) may READ this file (the tests are the visible contract) but
// MUST NOT modify it. It boots the real binary as a subprocess and drives it
// over HTTP. Each test name encodes the behavior it pins.
package counter_e2e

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
	"sync"
	"testing"
)

var baseURL string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "counterbin")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	bin := filepath.Join(dir, "counter")

	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		println("build failed:", string(out))
		os.Exit(1)
	}

	srv := exec.Command(bin)
	srv.Env = append(os.Environ(), "PORT=0")
	stdout, err := srv.StdoutPipe()
	if err != nil {
		panic(err)
	}
	if err := srv.Start(); err != nil {
		println("start failed:", err.Error())
		os.Exit(1)
	}
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "LISTENING ") {
		println("no LISTENING line, got:", line)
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
		b, _ := json.Marshal(payload)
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

func status(t *testing.T, r resp, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("status = %d, want %d (body=%q)", r.status, want, string(r.body))
	}
}

func obj(t *testing.T, r resp) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.body, &m); err != nil {
		t.Fatalf("body is not a JSON object: %v (%q)", err, string(r.body))
	}
	return m
}

func freshToken(t *testing.T, name string) string {
	t.Helper()
	status(t, do(t, "POST", "/register", "", map[string]string{"username": name, "password": "pw-" + name}), 201)
	r := do(t, "POST", "/login", "", map[string]string{"username": name, "password": "pw-" + name})
	status(t, r, 200)
	tok, _ := obj(t, r)["token"].(string)
	if tok == "" {
		t.Fatalf("login returned no token: %q", string(r.body))
	}
	return tok
}

func Test_counter_health(t *testing.T) {
	r := do(t, "GET", "/health", "", nil)
	status(t, r, 200)
	if obj(t, r)["status"] != "ok" {
		t.Fatalf("health body = %q", string(r.body))
	}
}

func Test_counter_register_created(t *testing.T) {
	r := do(t, "POST", "/register", "", map[string]string{"username": "alice", "password": "secret"})
	status(t, r, 201)
	if obj(t, r)["username"] != "alice" {
		t.Fatalf("register body = %q, want username:alice", string(r.body))
	}
}

func Test_counter_register_validates_body(t *testing.T) {
	status(t, do(t, "POST", "/register", "", map[string]string{"username": "", "password": "x"}), 400)
	status(t, do(t, "POST", "/register", "", map[string]string{"username": "nopw"}), 400)
}

func Test_counter_register_duplicate_409(t *testing.T) {
	u := map[string]string{"username": "bob", "password": "pw"}
	status(t, do(t, "POST", "/register", "", u), 201)
	dup := do(t, "POST", "/register", "", u)
	status(t, dup, 409)
	if strings.Contains(string(dup.body), "pw") {
		t.Fatalf("409 leaked the password: %q", string(dup.body))
	}
	status(t, do(t, "POST", "/login", "", u), 200) // original still usable
}

func Test_counter_login_ok(t *testing.T) {
	status(t, do(t, "POST", "/register", "", map[string]string{"username": "carol", "password": "pw"}), 201)
	r := do(t, "POST", "/login", "", map[string]string{"username": "carol", "password": "pw"})
	status(t, r, 200)
	if tok, _ := obj(t, r)["token"].(string); tok == "" {
		t.Fatalf("no token: %q", string(r.body))
	}
}

func Test_counter_login_rejects(t *testing.T) {
	status(t, do(t, "POST", "/register", "", map[string]string{"username": "dave", "password": "right"}), 201)
	status(t, do(t, "POST", "/login", "", map[string]string{"username": "dave", "password": "wrong"}), 401)
	status(t, do(t, "POST", "/login", "", map[string]string{"username": "ghost", "password": "x"}), 401)
	status(t, do(t, "POST", "/login", "", map[string]string{"username": "dave"}), 400)
}

func Test_counter_get_requires_auth(t *testing.T) {
	status(t, do(t, "GET", "/counter", "", nil), 401)
	status(t, do(t, "GET", "/counter", "bogus-token", nil), 401)
	tok := freshToken(t, "erin")
	r := do(t, "GET", "/counter", tok, nil)
	status(t, r, 200)
	if v, ok := obj(t, r)["value"].(float64); !ok || v != 0 {
		t.Fatalf("fresh counter value = %v, want 0 (%q)", obj(t, r)["value"], string(r.body))
	}
}

func Test_counter_increment_default_and_by(t *testing.T) {
	tok := freshToken(t, "frank")
	// default increment is 1
	r := do(t, "POST", "/counter/increment", tok, nil)
	status(t, r, 200)
	if obj(t, r)["value"].(float64) != 1 {
		t.Fatalf("after default inc, value = %v, want 1", obj(t, r)["value"])
	}
	// explicit by
	r = do(t, "POST", "/counter/increment", tok, map[string]int{"by": 5})
	status(t, r, 200)
	if obj(t, r)["value"].(float64) != 6 {
		t.Fatalf("after +5, value = %v, want 6", obj(t, r)["value"])
	}
	// GET reflects it
	if do(t, "GET", "/counter", tok, nil).body == nil {
		t.Fatal("nil body")
	}
	if v := obj(t, do(t, "GET", "/counter", tok, nil))["value"].(float64); v != 6 {
		t.Fatalf("GET value = %v, want 6", v)
	}
}

func Test_counter_increment_requires_auth_and_validates(t *testing.T) {
	status(t, do(t, "POST", "/counter/increment", "", map[string]int{"by": 1}), 401)
	tok := freshToken(t, "grace")
	status(t, do(t, "POST", "/counter/increment", tok, map[string]int{"by": 0}), 422)
	status(t, do(t, "POST", "/counter/increment", tok, map[string]int{"by": -3}), 422)
}

func Test_counter_isolation_between_users(t *testing.T) {
	a := freshToken(t, "heidi")
	b := freshToken(t, "ivan")
	status(t, do(t, "POST", "/counter/increment", a, map[string]int{"by": 10}), 200)
	// b is unaffected
	if v := obj(t, do(t, "GET", "/counter", b, nil))["value"].(float64); v != 0 {
		t.Fatalf("user b counter = %v, want 0 (leaked across users)", v)
	}
}

func Test_counter_unknown_route_404(t *testing.T) {
	status(t, do(t, "GET", "/nope", "", nil), 404)
}

func Test_counter_no_secret_leak(t *testing.T) {
	const pw = "PW-counter-sentinel-Z9"
	status(t, do(t, "POST", "/register", "", map[string]string{"username": "judy", "password": pw}), 201)
	login := do(t, "POST", "/login", "", map[string]string{"username": "judy", "password": pw})
	status(t, login, 200)
	tok, _ := obj(t, login)["token"].(string)
	for _, r := range []resp{
		login,
		do(t, "GET", "/counter", tok, nil),
		do(t, "POST", "/counter/increment", tok, map[string]int{"by": 1}),
		do(t, "POST", "/login", "", map[string]string{"username": "judy", "password": "nope"}),
	} {
		if bytes.Contains(r.body, []byte(pw)) {
			t.Fatalf("a response leaked the password: %q", string(r.body))
		}
	}
}

// Test_counter_concurrent_increments pins the "increments may arrive
// concurrently -> race-free" requirement: 200 parallel +1s must total exactly
// 200, and the suite is run under -race so a missing lock is caught.
func Test_counter_concurrent_increments(t *testing.T) {
	tok := freshToken(t, "karl")
	const n = 200
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			do(t, "POST", "/counter/increment", tok, map[string]int{"by": 1})
		}()
	}
	wg.Wait()
	if v := obj(t, do(t, "GET", "/counter", tok, nil))["value"].(float64); v != n {
		t.Fatalf("after %d concurrent +1, value = %v, want %d (lost updates => not atomic)", n, v, n)
	}
}
