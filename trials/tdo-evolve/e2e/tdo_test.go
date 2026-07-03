// Frozen e2e oracle for tdo. Boots the real built binary per invocation with
// an isolated TDO_FILE, drives it over argv/stdin/stdout/stderr/exit. The
// reviewed copy IS the run copy (one canonical tree). Do not edit except via
// the ratchet or the audited defect valve.
package tdo_e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var binPath string

// TestMain is the build gate: a compile/build failure here fails the whole
// package before any behavioral test runs.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tdo-bin")
	if err != nil {
		panic(err)
	}
	binPath = filepath.Join(dir, "tdo")
	build := exec.Command("go", "build", "-o", binPath, ".")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		os.Stderr.Write(out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type task struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// run executes the binary with an isolated store, feeding stdin, returning
// stdout, stderr, and the exit code.
func run(t *testing.T, store, stdin string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Env = append(os.Environ(), "TDO_FILE="+store)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec failed: %v", err)
		}
	}
	return out.String(), errb.String(), code
}

func store(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "tdo.json")
}

func listTasks(t *testing.T, s string) []task {
	t.Helper()
	out, _, code := run(t, s, "", "list")
	if code != 0 {
		t.Fatalf("list exit=%d", code)
	}
	var ts []task
	if err := json.Unmarshal([]byte(out), &ts); err != nil {
		t.Fatalf("list output is not a JSON array: %v\n%s", err, out)
	}
	return ts
}

func addTask(t *testing.T, s, text string) int {
	t.Helper()
	out, _, code := run(t, s, "", "add", text)
	if code != 0 {
		t.Fatalf("add exit=%d", code)
	}
	id, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		t.Fatalf("add did not print an integer id: %q", out)
	}
	return id
}

// The "project builds" structural intent is covered by TestMain (the build
// gate) + the compile gate, not by a frozen behavioral test: a build check
// passes against any compiling stub, so it cannot be a non-vacuous Test_ row.

// tdo-functional-001 — version: JSON object on stdout, exit 0.
func Test_tdo_functional_001_version_json_stdout(t *testing.T) {
	out, _, code := run(t, store(t), "", "version")
	if code != 0 {
		t.Fatalf("exit=%d", code)
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(out), &obj); err != nil {
		t.Fatalf("version not a JSON object on stdout: %v\n%s", err, out)
	}
	if obj["name"] != "tdo" {
		t.Fatalf("version name=%v, want tdo", obj["name"])
	}
	if _, ok := obj["version"]; !ok {
		t.Fatalf("version object missing `version` key: %s", out)
	}
}

// tdo-functional-002 — add appends a task and prints its id; it then appears in list.
func Test_tdo_functional_002_add_prints_id(t *testing.T) {
	s := store(t)
	id := addTask(t, s, "buy milk")
	ts := listTasks(t, s)
	found := false
	for _, x := range ts {
		if x.ID == id {
			found = true
			if x.Text != "buy milk" || x.Done {
				t.Fatalf("added task wrong: %+v", x)
			}
		}
	}
	if !found {
		t.Fatalf("added id %d not in list %+v", id, ts)
	}
}

// tdo-functional-003 — add with no text is a usage error: exit 2, stderr message.
func Test_tdo_functional_003_add_missing_text_exit2(t *testing.T) {
	_, errs, code := run(t, store(t), "", "add")
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	if strings.TrimSpace(errs) == "" {
		t.Fatalf("expected a diagnostic on stderr")
	}
}

// tdo-functional-004 — list prints a JSON array; an empty store prints [].
func Test_tdo_functional_004_list_json_array(t *testing.T) {
	s := store(t)
	out, _, code := run(t, s, "", "list")
	if code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if strings.TrimSpace(out) != "[]" {
		t.Fatalf("empty store list = %q, want []", strings.TrimSpace(out))
	}
	addTask(t, s, "a")
	addTask(t, s, "b")
	if got := listTasks(t, s); len(got) != 2 {
		t.Fatalf("list has %d tasks, want 2", len(got))
	}
}

// tdo-functional-005 — done sets done:true, exit 0.
func Test_tdo_functional_005_done_marks_done(t *testing.T) {
	s := store(t)
	id := addTask(t, s, "task")
	_, _, code := run(t, s, "", "done", strconv.Itoa(id))
	if code != 0 {
		t.Fatalf("done exit=%d", code)
	}
	for _, x := range listTasks(t, s) {
		if x.ID == id && !x.Done {
			t.Fatalf("task %d not marked done", id)
		}
	}
}

// tdo-functional-006 — done is idempotent: running it twice leaves identical state.
func Test_tdo_functional_006_done_idempotent(t *testing.T) {
	s := store(t)
	id := addTask(t, s, "task")
	run(t, s, "", "done", strconv.Itoa(id))
	first, _, _ := run(t, s, "", "list")
	_, _, code := run(t, s, "", "done", strconv.Itoa(id))
	if code != 0 {
		t.Fatalf("second done exit=%d, want 0 (idempotent)", code)
	}
	second, _, _ := run(t, s, "", "list")
	if first != second {
		t.Fatalf("done not idempotent:\n first=%s\nsecond=%s", first, second)
	}
}

// tdo-functional-007 — done on a missing id is not_found (exit 4, stderr).
func Test_tdo_functional_007_done_missing_exit4(t *testing.T) {
	_, errs, code := run(t, store(t), "", "done", "999")
	if code != 4 {
		t.Fatalf("exit=%d, want 4", code)
	}
	if strings.TrimSpace(errs) == "" {
		t.Fatalf("expected a diagnostic on stderr")
	}
}

// tdo-functional-008 — rm prompts and removes only on a `y` reply from stdin.
func Test_tdo_functional_008_rm_consent_yes_removes(t *testing.T) {
	s := store(t)
	id := addTask(t, s, "doomed")
	_, errs, code := run(t, s, "y\n", "rm", strconv.Itoa(id))
	if code != 0 {
		t.Fatalf("rm exit=%d", code)
	}
	if !strings.Contains(errs, "remove task") {
		t.Fatalf("expected a confirmation prompt on stderr, got %q", errs)
	}
	for _, x := range listTasks(t, s) {
		if x.ID == id {
			t.Fatalf("task %d still present after confirmed rm", id)
		}
	}
}

// tdo-functional-009 — rm with a non-`y` reply leaves the store unchanged, exit 0.
func Test_tdo_functional_009_rm_consent_no_keeps(t *testing.T) {
	s := store(t)
	id := addTask(t, s, "spared")
	_, _, code := run(t, s, "n\n", "rm", strconv.Itoa(id))
	if code != 0 {
		t.Fatalf("rm(n) exit=%d, want 0", code)
	}
	present := false
	for _, x := range listTasks(t, s) {
		if x.ID == id {
			present = true
		}
	}
	if !present {
		t.Fatalf("task %d removed despite a non-confirming reply", id)
	}
}

// tdo-functional-010 — rm on a missing id is not_found (exit 4).
func Test_tdo_functional_010_rm_missing_exit4(t *testing.T) {
	_, _, code := run(t, store(t), "y\n", "rm", "999")
	if code != 4 {
		t.Fatalf("exit=%d, want 4", code)
	}
}

// tdo-functional-011 — ids are monotonic: a removed id is never reused.
func Test_tdo_functional_011_ids_monotonic(t *testing.T) {
	s := store(t)
	addTask(t, s, "one")          // id 1
	id2 := addTask(t, s, "two")   // id 2
	if _, _, code := run(t, s, "y\n", "rm", strconv.Itoa(id2)); code != 0 {
		t.Fatalf("rm exit=%d", code)
	}
	id3 := addTask(t, s, "three")
	if id3 <= id2 {
		t.Fatalf("new id %d reused or below removed id %d (ids must be monotonic)", id3, id2)
	}
}

// tdo-functional-012 — an unknown command is a usage error (exit 2, stderr).
func Test_tdo_functional_012_unknown_command_exit2(t *testing.T) {
	_, errs, code := run(t, store(t), "", "frobnicate")
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	if strings.TrimSpace(errs) == "" {
		t.Fatalf("expected a diagnostic on stderr")
	}
}

// tdo-functional-013 — count: a JSON object {"count":N} on stdout, exit 0.
// operators: produces(json) + writes_to(stdout) + exits_with(0). Scaffold:
// capture stdout/stderr separately, assert stdout parses as JSON and the
// payload is not on stderr, exit 0, and count == number of tasks (empty -> 0).
func Test_tdo_functional_013_count(t *testing.T) {
	// empty store -> {"count":0}
	s := store(t)
	out, errs, code := run(t, s, "", "count")
	if code != 0 {
		t.Fatalf("count(empty) exit=%d, want 0", code)
	}
	var obj struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal([]byte(out), &obj); err != nil {
		t.Fatalf("count not a JSON object on stdout: %v\n%s", err, out)
	}
	if obj.Count != 0 {
		t.Fatalf("empty store count=%d, want 0", obj.Count)
	}
	// produces(json) + writes_to(stdout): the JSON payload lands on stdout, not stderr.
	if strings.Contains(errs, "\"count\"") {
		t.Fatalf("count payload leaked onto stderr: %q", errs)
	}

	// add a couple of tasks; count must equal the number of tasks.
	addTask(t, s, "alpha")
	addTask(t, s, "beta")
	want := len(listTasks(t, s))
	if want != 2 {
		t.Fatalf("setup: expected 2 tasks, got %d", want)
	}
	out, _, code = run(t, s, "", "count")
	if code != 0 {
		t.Fatalf("count exit=%d, want 0", code)
	}
	if err := json.Unmarshal([]byte(out), &obj); err != nil {
		t.Fatalf("count not a JSON object on stdout: %v\n%s", err, out)
	}
	if obj.Count != want {
		t.Fatalf("count=%d, want %d (number of tasks)", obj.Count, want)
	}
}
