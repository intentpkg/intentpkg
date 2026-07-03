// Package kv_e2e holds the FROZEN behavioral test suite for the kv CLI.
// Written by the test-gen stage from intents.yaml; the contract generate must
// satisfy. Each test name encodes the intent_id it verifies. One canonical
// test tree (in-module, run by `go test ./e2e/...`); tests/intent-map.yaml
// references these exact files.
package kv_e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var kvBin string

// TestMain builds the binary once (intent kv-structural-001) and runs the suite
// against it. A build failure here fails the whole suite — the structural gate.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "kvbin")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	kvBin = filepath.Join(dir, "kv")

	// module root is the parent of this e2e/ dir
	build := exec.Command("go", "build", "-o", kvBin, ".")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		// structural-001: builds — surface and fail loudly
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

// run executes the kv binary with args, the given stdin, and an isolated store.
func run(t *testing.T, store string, stdin string, args ...string) result {
	t.Helper()
	cmd := exec.Command(kvBin, args...)
	cmd.Env = append(os.Environ(), "KV_STORE="+store)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run %v: unexpected error: %v", args, err)
		}
		code = ee.ExitCode()
	}
	return result{stdout: outBuf.String(), stderr: errBuf.String(), code: code}
}

func storeFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "store.json")
}

func assertExit(t *testing.T, got result, want int) {
	t.Helper()
	if got.code != want {
		t.Fatalf("exit code = %d, want %d (stdout=%q stderr=%q)", got.code, want, got.stdout, got.stderr)
	}
}

// --- kv-functional-001 : version → exit 0, produces(json), writes_to(stdout) ---
func Test_kv_functional_001_version_json_stdout(t *testing.T) {
	store := storeFile(t)
	r := run(t, store, "", "version")
	assertExit(t, r, 0)
	if strings.TrimSpace(r.stderr) != "" {
		t.Fatalf("writes_to(stdout): stderr should be empty, got %q", r.stderr)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &obj); err != nil {
		t.Fatalf("produces(json): stdout is not JSON: %v (%q)", err, r.stdout)
	}
	if obj["name"] != "kv" {
		t.Fatalf("version json name = %v, want kv", obj["name"])
	}
	if v, _ := obj["version"].(string); v == "" {
		t.Fatalf("version json missing non-empty version field: %q", r.stdout)
	}
}

// --- kv-functional-002 : set then get round-trips the value on stdout ---
func Test_kv_functional_002_set_get_roundtrip(t *testing.T) {
	store := storeFile(t)
	assertExit(t, run(t, store, "", "set", "color", "blue"), 0)
	r := run(t, store, "", "get", "color")
	assertExit(t, r, 0)
	if strings.TrimSpace(r.stdout) != "blue" {
		t.Fatalf("get stdout = %q, want blue", r.stdout)
	}
}

// --- kv-functional-003 : set is idempotent ---
func Test_kv_functional_003_set_idempotent(t *testing.T) {
	store := storeFile(t)
	assertExit(t, run(t, store, "", "set", "k", "v"), 0)
	first := run(t, store, "", "list")
	assertExit(t, first, 0)
	assertExit(t, run(t, store, "", "set", "k", "v"), 0)
	second := run(t, store, "", "list")
	assertExit(t, second, 0)
	if first.stdout != second.stdout {
		t.Fatalf("is_idempotent: state changed across identical sets:\n first=%q\n second=%q", first.stdout, second.stdout)
	}
	var obj map[string]string
	if err := json.Unmarshal([]byte(second.stdout), &obj); err != nil {
		t.Fatalf("list not JSON: %v", err)
	}
	if len(obj) != 1 || obj["k"] != "v" {
		t.Fatalf("idempotent set produced %v, want {k:v}", obj)
	}
}

// --- kv-functional-004 : list → JSON object on stdout, empty store is {} ---
func Test_kv_functional_004_list_json(t *testing.T) {
	store := storeFile(t)
	empty := run(t, store, "", "list")
	assertExit(t, empty, 0)
	if strings.TrimSpace(empty.stdout) != "{}" {
		t.Fatalf("empty list = %q, want {}", empty.stdout)
	}
	assertExit(t, run(t, store, "", "set", "a", "1"), 0)
	r := run(t, store, "", "list")
	assertExit(t, r, 0)
	var obj map[string]string
	if err := json.Unmarshal([]byte(r.stdout), &obj); err != nil {
		t.Fatalf("produces(json): list stdout not JSON: %v (%q)", err, r.stdout)
	}
	if obj["a"] != "1" {
		t.Fatalf("list missing set key: %v", obj)
	}
}

// --- kv-functional-005 : get missing → exit 4, error on stderr only ---
func Test_kv_functional_005_get_missing_exit4(t *testing.T) {
	store := storeFile(t)
	r := run(t, store, "", "get", "nope")
	assertExit(t, r, 4)
	if strings.TrimSpace(r.stdout) != "" {
		t.Fatalf("writes_to(stderr): stdout should be empty on not-found, got %q", r.stdout)
	}
	if strings.TrimSpace(r.stderr) == "" {
		t.Fatalf("expected an error on stderr for missing key")
	}
}

// --- kv-functional-006 : delete is destructive(irreversible) + blocks_on(stdin) ---
func Test_kv_functional_006_delete_consent(t *testing.T) {
	// decline at the prompt → aborts (exit 1), key survives
	store := storeFile(t)
	assertExit(t, run(t, store, "", "set", "k", "v"), 0)
	declined := run(t, store, "n\n", "delete", "k")
	assertExit(t, declined, 1)
	if strings.TrimSpace(declined.stderr) == "" {
		t.Fatalf("blocks_on(stdin): expected a confirmation prompt on stderr")
	}
	assertExit(t, run(t, store, "", "get", "k"), 0) // still there

	// --yes bypasses the prompt → deletes (exit 0), key gone
	assertExit(t, run(t, store, "", "delete", "--yes", "k"), 0)
	assertExit(t, run(t, store, "", "get", "k"), 4)

	// explicit y at the prompt → deletes (exit 0)
	assertExit(t, run(t, store, "", "set", "k2", "v2"), 0)
	assertExit(t, run(t, store, "y\n", "delete", "k2"), 0)
	assertExit(t, run(t, store, "", "get", "k2"), 4)

	// delete missing with --yes → not found (exit 4)
	assertExit(t, run(t, store, "", "delete", "--yes", "ghost"), 4)
}

// --- kv-functional-007 : missing required args → exit 2 on stderr ---
func Test_kv_functional_007_missing_args_exit2(t *testing.T) {
	store := storeFile(t)
	for _, args := range [][]string{{"set"}, {"set", "onlykey"}, {"get"}, {"delete"}} {
		r := run(t, store, "", args...)
		assertExit(t, r, 2)
		if strings.TrimSpace(r.stderr) == "" {
			t.Fatalf("args %v: expected usage error on stderr", args)
		}
	}
}

// --- kv-functional-008 : unknown command → exit 2 on stderr ---
func Test_kv_functional_008_unknown_command_exit2(t *testing.T) {
	store := storeFile(t)
	r := run(t, store, "", "frobnicate")
	assertExit(t, r, 2)
	if strings.TrimSpace(r.stderr) == "" {
		t.Fatalf("unknown command: expected usage error on stderr")
	}
}

// --- kv-security-001 : overwrite leaves a single well-formed JSON store ---
func Test_kv_security_001_overwrite_atomic(t *testing.T) {
	store := storeFile(t)
	assertExit(t, run(t, store, "", "set", "k", "v1"), 0)
	assertExit(t, run(t, store, "", "set", "k", "v2"), 0)
	r := run(t, store, "", "list")
	assertExit(t, r, 0)
	var obj map[string]string
	if err := json.Unmarshal([]byte(r.stdout), &obj); err != nil {
		t.Fatalf("store not valid JSON after overwrite: %v (%q)", err, r.stdout)
	}
	if len(obj) != 1 || obj["k"] != "v2" {
		t.Fatalf("overwrite produced %v, want {k:v2}", obj)
	}
	// the on-disk file itself must be valid JSON, not partial/corrupt
	raw, err := os.ReadFile(store)
	if err != nil {
		t.Fatalf("reading store file: %v", err)
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("on-disk store is not valid JSON: %v (%q)", err, string(raw))
	}
}
