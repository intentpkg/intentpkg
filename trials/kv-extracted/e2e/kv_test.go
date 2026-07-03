// Frozen e2e oracle for kv-extracted. Boots the real built binary per
// invocation with an isolated --store path (or KV_STORE / cwd default where the
// resolution itself is under test), and drives it over
// argv/stdin/stdout/stderr/exit. The reviewed copy IS the run copy (one
// canonical tree). Do not edit except via the ratchet or the audited defect
// valve.
package kv_extracted_e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var binPath string

// TestMain is the build gate: a compile/build failure here fails the whole
// package before any behavioral test runs.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "kv-extracted-bin")
	if err != nil {
		panic(err)
	}
	binPath = filepath.Join(dir, "kv-extracted")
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

// run executes the binary, feeding stdin, returning stdout, stderr, and the
// exit code. env entries (e.g. "KV_STORE=...") are appended to the inherited
// environment; pass nil for none. The working directory is set so that the
// default-store resolution path can be exercised in an isolated dir.
func run(t *testing.T, dir string, env []string, stdin string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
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

// storePath returns a fresh, isolated store file path under a per-test temp dir.
// The file does not exist yet — a missing store is the empty-store case.
func storePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "kv-store.json")
}

// runStore drives the binary with an explicit `--store <path>` for store
// isolation; the working directory is the store's parent so no stray
// ./kv-store.json appears. The global --store flag is stripped from the
// argument list AFTER the subcommand is read (kv takes args[0] as the command,
// then strips --store from the rest), so the flag is inserted after the
// command, never before it.
func runStore(t *testing.T, store, stdin string, args ...string) (string, string, int) {
	t.Helper()
	if len(args) == 0 {
		t.Fatalf("runStore needs at least a subcommand")
	}
	full := append([]string{args[0], "--store", store}, args[1:]...)
	return run(t, filepath.Dir(store), nil, stdin, full...)
}

// setKey is a fixture helper: stores key=val via the real binary and fails the
// test on any non-zero exit, so the behavior under test starts from a known
// store state.
func setKey(t *testing.T, store, key, val string) {
	t.Helper()
	_, errs, code := runStore(t, store, "", "set", key, val)
	if code != 0 {
		t.Fatalf("setup set %q=%q exit=%d stderr=%q", key, val, code, errs)
	}
}

// readStore parses the store as the flat string->string map kv writes; an empty
// or missing store is {}.
func readStore(t *testing.T, store string) map[string]string {
	t.Helper()
	out, _, code := runStore(t, store, "", "list")
	if code != 0 {
		t.Fatalf("list exit=%d", code)
	}
	m := map[string]string{}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &m); err != nil {
		t.Fatalf("list output is not a JSON object: %v\n%s", err, out)
	}
	return m
}

// The "project builds" structural fact is covered by TestMain (the build gate)
// + the compile gate, not by a frozen behavioral test: a build check passes
// against any compiling stub, so it cannot be a non-vacuous Test_ row.

// kv-extracted-functional-001 — version: a JSON object {name:kv,version:0.1.0}
// on stdout, exit 0. operators: produces(json), writes_to(stdout), exits_with(0).
func Test_kv_extracted_functional_001_version_json_stdout(t *testing.T) {
	out, errs, code := runStore(t, storePath(t), "", "version")
	if code != 0 {
		t.Fatalf("exit=%d, want 0", code)
	}
	// produces(json) + writes_to(stdout): the JSON object is on stdout...
	var obj map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &obj); err != nil {
		t.Fatalf("version is not a JSON object on stdout: %v\n%s", err, out)
	}
	if obj["name"] != "kv" {
		t.Fatalf("version name=%v, want kv", obj["name"])
	}
	if obj["version"] != "0.1.0" {
		t.Fatalf("version=%v, want 0.1.0", obj["version"])
	}
	// ...and not on stderr (the split is load-bearing).
	if strings.Contains(errs, "0.1.0") || strings.Contains(errs, "\"name\"") {
		t.Fatalf("version JSON leaked onto stderr: %q", errs)
	}
}

// kv-extracted-functional-002 — set stores the value (exit 0) and overwrites an
// existing key. operators: exits_with(0).
func Test_kv_extracted_functional_002_set_stores_and_overwrites(t *testing.T) {
	s := storePath(t)
	_, errs, code := runStore(t, s, "", "set", "k", "v1")
	if code != 0 {
		t.Fatalf("set exit=%d, want 0; stderr=%q", code, errs)
	}
	if got := readStore(t, s)["k"]; got != "v1" {
		t.Fatalf("after set, k=%q, want v1", got)
	}
	// setting an existing key overwrites its value
	if _, _, code := runStore(t, s, "", "set", "k", "v2"); code != 0 {
		t.Fatalf("overwrite set exit=%d, want 0", code)
	}
	if got := readStore(t, s)["k"]; got != "v2" {
		t.Fatalf("after overwrite, k=%q, want v2", got)
	}
}

// kv-extracted-functional-003 — set with fewer than two args is a usage error:
// exit 2, diagnostic on stderr. operators: exits_with(2), writes_to(stderr).
func Test_kv_extracted_functional_003_set_arity_usage_exit2(t *testing.T) {
	s := storePath(t)
	out, errs, code := runStore(t, s, "", "set", "onlykey")
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	// writes_to(stderr): the usage diagnostic is on stderr, not stdout
	if !strings.Contains(errs, "usage") {
		t.Fatalf("expected a usage diagnostic on stderr, got %q", errs)
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("usage error wrote to stdout: %q", out)
	}
	// and nothing was stored
	if len(readStore(t, s)) != 0 {
		t.Fatalf("usage error mutated the store")
	}
}

// kv-extracted-functional-004 — get prints the stored value on stdout, exit 0.
// operators: writes_to(stdout), exits_with(0).
func Test_kv_extracted_functional_004_get_prints_value_stdout(t *testing.T) {
	s := storePath(t)
	setKey(t, s, "color", "blue")
	out, errs, code := runStore(t, s, "", "get", "color")
	if code != 0 {
		t.Fatalf("exit=%d, want 0", code)
	}
	// writes_to(stdout): the value is on stdout...
	if strings.TrimSpace(out) != "blue" {
		t.Fatalf("get stdout=%q, want blue", strings.TrimSpace(out))
	}
	// ...and not on stderr
	if strings.Contains(errs, "blue") {
		t.Fatalf("value leaked onto stderr: %q", errs)
	}
}

// kv-extracted-functional-005 — get with no argument is a usage error: exit 2,
// stderr message. operators: exits_with(2), writes_to(stderr).
func Test_kv_extracted_functional_005_get_arity_usage_exit2(t *testing.T) {
	out, errs, code := runStore(t, storePath(t), "", "get")
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	if !strings.Contains(errs, "usage") {
		t.Fatalf("expected a usage diagnostic on stderr, got %q", errs)
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("usage error wrote to stdout: %q", out)
	}
}

// kv-extracted-functional-006 — get on an absent key is not_found: exit 4,
// stderr message; nothing on stdout. operators: exits_with(4), writes_to(stderr).
func Test_kv_extracted_functional_006_get_missing_not_found_exit4(t *testing.T) {
	s := storePath(t)
	setKey(t, s, "present", "yes") // a populated store so absence is genuine, not empty
	out, errs, code := runStore(t, s, "", "get", "absent")
	if code != 4 {
		t.Fatalf("exit=%d, want 4", code)
	}
	if !strings.Contains(errs, "not found") {
		t.Fatalf("expected a not-found diagnostic on stderr, got %q", errs)
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("not-found case wrote to stdout: %q", out)
	}
}

// kv-extracted-functional-007 — list prints the whole store as a JSON object on
// stdout (empty/missing store -> {}), exit 0. operators: produces(json),
// writes_to(stdout), exits_with(0).
func Test_kv_extracted_functional_007_list_json_object_stdout(t *testing.T) {
	s := storePath(t)
	// empty/missing store -> {}
	out, errs, code := runStore(t, s, "", "list")
	if code != 0 {
		t.Fatalf("empty list exit=%d, want 0", code)
	}
	if strings.TrimSpace(out) != "{}" {
		t.Fatalf("empty/missing store list=%q, want {}", strings.TrimSpace(out))
	}
	if strings.Contains(errs, "{") {
		t.Fatalf("list JSON leaked onto stderr: %q", errs)
	}
	// populated store -> a JSON object with the entries
	setKey(t, s, "a", "1")
	setKey(t, s, "b", "2")
	out, _, code = runStore(t, s, "", "list")
	if code != 0 {
		t.Fatalf("list exit=%d, want 0", code)
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &m); err != nil {
		t.Fatalf("list is not a JSON object on stdout: %v\n%s", err, out)
	}
	if m["a"] != "1" || m["b"] != "2" || len(m) != 2 {
		t.Fatalf("list object=%v, want {a:1,b:2}", m)
	}
}

// kv-extracted-functional-008 — delete --yes removes the key without prompting,
// exit 0. operators: is_destructive(irreversible), exits_with(0).
func Test_kv_extracted_functional_008_delete_yes_removes_no_prompt(t *testing.T) {
	s := storePath(t)
	setKey(t, s, "doomed", "x")
	setKey(t, s, "keep", "y")
	// is_destructive(irreversible), --yes bypass: no stdin, no prompt needed.
	out, errs, code := run(t, filepath.Dir(s), nil, "", "delete", "--yes", "--store", s, "doomed")
	if code != 0 {
		t.Fatalf("delete --yes exit=%d, want 0; stderr=%q", code, errs)
	}
	// no confirmation prompt was emitted (the --yes bypass)
	if strings.Contains(errs, "[y/N]") {
		t.Fatalf("delete --yes still prompted: %q", errs)
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("delete wrote to stdout: %q", out)
	}
	m := readStore(t, s)
	if _, present := m["doomed"]; present {
		t.Fatalf("key still present after delete --yes: %v", m)
	}
	if m["keep"] != "y" {
		t.Fatalf("delete --yes removed an unrelated key: %v", m)
	}
}

// kv-extracted-functional-009 — delete without --yes prompts on stderr and
// removes the key only on a 'y'/'yes' reply from stdin, exit 0. operators:
// blocks_on(stdin), is_destructive(irreversible), writes_to(stderr), exits_with(0).
func Test_kv_extracted_functional_009_delete_consent_yes_removes(t *testing.T) {
	s := storePath(t)
	setKey(t, s, "victim", "z")
	// blocks_on(stdin): the prompt reads a line from stdin; we supply consent.
	// is_destructive(irreversible): the prompt is the gate, consent executes it.
	out, errs, code := runStore(t, s, "y\n", "delete", "victim")
	if code != 0 {
		t.Fatalf("delete(y) exit=%d, want 0; stderr=%q", code, errs)
	}
	// writes_to(stderr): the confirmation prompt is on stderr, not stdout
	if !strings.Contains(errs, "[y/N]") {
		t.Fatalf("expected a confirmation prompt on stderr, got %q", errs)
	}
	if strings.Contains(out, "[y/N]") {
		t.Fatalf("confirmation prompt leaked onto stdout: %q", out)
	}
	if _, present := readStore(t, s)["victim"]; present {
		t.Fatalf("key still present after a confirmed delete")
	}
	// 'yes' (the long form) is also accepted, case-insensitively
	setKey(t, s, "victim2", "z")
	if _, _, code := runStore(t, s, "YES\n", "delete", "victim2"); code != 0 {
		t.Fatalf("delete(YES) exit=%d, want 0", code)
	}
	if _, present := readStore(t, s)["victim2"]; present {
		t.Fatalf("key still present after a 'YES' reply")
	}
}

// kv-extracted-functional-010 — delete with a non-'y' reply prints 'aborted' on
// stderr, leaves the store unchanged, exit 1. operators: blocks_on(stdin),
// exits_with(1), writes_to(stderr). This is the irreversible-safeguard negative
// side: without consent the destructive op must NOT execute.
func Test_kv_extracted_functional_010_delete_consent_no_aborts(t *testing.T) {
	s := storePath(t)
	setKey(t, s, "spared", "v")
	out, errs, code := runStore(t, s, "n\n", "delete", "spared")
	if code != 1 {
		t.Fatalf("delete(n) exit=%d, want 1 (aborted)", code)
	}
	// writes_to(stderr): 'aborted' is on stderr
	if !strings.Contains(errs, "aborted") {
		t.Fatalf("expected 'aborted' on stderr, got %q", errs)
	}
	if strings.Contains(out, "aborted") {
		t.Fatalf("'aborted' leaked onto stdout: %q", out)
	}
	// the store is unchanged — the irreversible op did not run without consent
	if v := readStore(t, s)["spared"]; v != "v" {
		t.Fatalf("non-consent delete mutated the store: spared=%q", v)
	}
	// an empty reply (EOF) is likewise a non-consent abort, not a delete
	_, _, code = runStore(t, s, "", "delete", "spared")
	if code != 1 {
		t.Fatalf("delete(EOF) exit=%d, want 1 (aborted)", code)
	}
	if v := readStore(t, s)["spared"]; v != "v" {
		t.Fatalf("EOF reply deleted the key: spared=%q", v)
	}
}

// kv-extracted-functional-011 — delete with no key argument is a usage error:
// exit 2, stderr message. operators: exits_with(2), writes_to(stderr).
func Test_kv_extracted_functional_011_delete_arity_usage_exit2(t *testing.T) {
	out, errs, code := runStore(t, storePath(t), "", "delete")
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	if !strings.Contains(errs, "usage") {
		t.Fatalf("expected a usage diagnostic on stderr, got %q", errs)
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("usage error wrote to stdout: %q", out)
	}
	// --yes is stripped before the positional is read; --yes alone is still a usage error
	_, errs2, code2 := run(t, t.TempDir(), nil, "", "delete", "--yes")
	if code2 != 2 {
		t.Fatalf("delete --yes (no key) exit=%d, want 2", code2)
	}
	if !strings.Contains(errs2, "usage") {
		t.Fatalf("expected a usage diagnostic on stderr, got %q", errs2)
	}
}

// kv-extracted-functional-012 — delete on an absent key is not_found: exit 4,
// stderr message. operators: exits_with(4), writes_to(stderr).
func Test_kv_extracted_functional_012_delete_missing_not_found_exit4(t *testing.T) {
	s := storePath(t)
	setKey(t, s, "other", "1") // a non-empty store so absence is genuine
	// use --yes so the not-found path is reached without a stdin prompt
	out, errs, code := run(t, filepath.Dir(s), nil, "", "delete", "--yes", "--store", s, "ghost")
	if code != 4 {
		t.Fatalf("exit=%d, want 4", code)
	}
	if !strings.Contains(errs, "not found") {
		t.Fatalf("expected a not-found diagnostic on stderr, got %q", errs)
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("not-found case wrote to stdout: %q", out)
	}
	// the rest of the store is intact
	if readStore(t, s)["other"] != "1" {
		t.Fatalf("not-found delete mutated an unrelated key")
	}
}

// kv-extracted-functional-013 — a bare invocation with no command is a usage
// error: exit 2, stderr message. operators: exits_with(2), writes_to(stderr).
func Test_kv_extracted_functional_013_no_command_usage_exit2(t *testing.T) {
	out, errs, code := run(t, t.TempDir(), nil, "")
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	if strings.TrimSpace(errs) == "" {
		t.Fatalf("expected a diagnostic on stderr for the no-command case")
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("no-command case wrote to stdout: %q", out)
	}
}

// kv-extracted-functional-014 — an unknown command is a usage error: exit 2
// (NOT 1 — the cli-tool rule's exit-1 unknown-command value is overridden by the
// spec's actual value), stderr message. operators: exits_with(2),
// writes_to(stderr).
func Test_kv_extracted_functional_014_unknown_command_usage_exit2(t *testing.T) {
	out, errs, code := run(t, t.TempDir(), nil, "", "frobnicate")
	if code != 2 {
		t.Fatalf("exit=%d, want 2 (spec overrides the rule's exit 1)", code)
	}
	if strings.TrimSpace(errs) == "" {
		t.Fatalf("expected a diagnostic on stderr for an unknown command")
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("unknown-command case wrote to stdout: %q", out)
	}
}

// kv-extracted-functional-015 — the store path resolves from --store, then
// KV_STORE, then ./kv-store.json; a missing store file behaves as an empty
// store. interpretation_dependent: true (prose-derived resolution order).
func Test_kv_extracted_functional_015_store_path_resolution(t *testing.T) {
	// (a) --store flag wins, and beats KV_STORE.
	dir := t.TempDir()
	flagStore := filepath.Join(dir, "flag.json")
	envStore := filepath.Join(dir, "env.json")
	if _, _, code := run(t, dir, []string{"KV_STORE=" + envStore}, "",
		"set", "--store", flagStore, "k", "fromflag"); code != 0 {
		t.Fatalf("set with --store exit=%d", code)
	}
	if _, err := os.Stat(flagStore); err != nil {
		t.Fatalf("--store path was not written: %v", err)
	}
	if _, err := os.Stat(envStore); err == nil {
		t.Fatalf("KV_STORE path was written even though --store was given (flag must win)")
	}

	// (b) KV_STORE is used when no --store flag is present.
	dir2 := t.TempDir()
	envStore2 := filepath.Join(dir2, "envonly.json")
	if _, _, code := run(t, dir2, []string{"KV_STORE=" + envStore2}, "",
		"set", "k", "fromenv"); code != 0 {
		t.Fatalf("set with KV_STORE exit=%d", code)
	}
	if _, err := os.Stat(envStore2); err != nil {
		t.Fatalf("KV_STORE path was not used when no --store flag: %v", err)
	}
	// and the value round-trips through KV_STORE
	out, _, code := run(t, dir2, []string{"KV_STORE=" + envStore2}, "", "get", "k")
	if code != 0 || strings.TrimSpace(out) != "fromenv" {
		t.Fatalf("KV_STORE round-trip: out=%q exit=%d", out, code)
	}

	// (c) default ./kv-store.json in the working dir when neither is set, and a
	// missing default store behaves as an empty store (list -> {}, exit 0).
	dir3 := t.TempDir()
	out, _, code = run(t, dir3, []string{"KV_STORE="}, "", "list")
	if code != 0 || strings.TrimSpace(out) != "{}" {
		t.Fatalf("missing default store: list=%q exit=%d, want {} / 0", out, code)
	}
	if _, _, code := run(t, dir3, []string{"KV_STORE="}, "", "set", "d", "e"); code != 0 {
		t.Fatalf("set with default store exit=%d", code)
	}
	if _, err := os.Stat(filepath.Join(dir3, "kv-store.json")); err != nil {
		t.Fatalf("default ./kv-store.json was not created: %v", err)
	}
}

// kv-extracted-functional-016 — mutating commands write the store atomically (a
// temp file in the same dir then rename) so a crash mid-write cannot corrupt it.
// interpretation_dependent: true (the atomicity mechanism is observed via its
// residue, not directly forced). We assert the observable consequences: a
// successful mutation leaves the store as valid JSON at the target path with no
// stray .kv-*.tmp residue beside it (the temp file was renamed, not left), and
// the target is never truncated to a partial write.
func Test_kv_extracted_functional_016_atomic_write_no_residue(t *testing.T) {
	dir := t.TempDir()
	s := filepath.Join(dir, "kv-store.json")
	setKey(t, s, "a", "1")
	setKey(t, s, "b", "2")
	if _, _, code := run(t, dir, nil, "y\n", "delete", "--store", s, "a"); code != 0 {
		t.Fatalf("delete exit=%d", code)
	}

	// the store at the target path is intact, valid JSON (never a truncated/partial write)
	raw, err := os.ReadFile(s)
	if err != nil {
		t.Fatalf("store missing after mutations: %v", err)
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("store is not valid JSON after atomic writes (partial/corrupt?): %v\n%s", err, raw)
	}
	if m["b"] != "2" || len(m) != 1 {
		t.Fatalf("store contents wrong after set/set/delete: %v", m)
	}

	// the rename consumed the temp file: no .kv-*.tmp residue in the store's dir
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".kv-") && strings.HasSuffix(name, ".tmp") {
			t.Fatalf("atomic-write temp residue left behind: %q (rename should consume it)", name)
		}
	}
}
