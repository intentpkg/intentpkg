package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// historyKinds re-parses a ledger file and returns the `kind:` of each history
// entry, asserting the result is valid YAML with a real history sequence.
func historyKinds(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	parsed, err := parseYAML(string(b))
	if err != nil {
		t.Fatalf("appendHistoryEntry produced invalid YAML: %v\n---\n%s", err, b)
	}
	m, ok := parsed.(map[string]any)
	if !ok {
		t.Fatalf("top level is not a mapping: %T", parsed)
	}
	hist, ok := m["history"].([]any)
	if !ok {
		t.Fatalf("history is not a sequence: %#v", m["history"])
	}
	var kinds []string
	for _, h := range hist {
		if hm, ok := h.(map[string]any); ok {
			kinds = append(kinds, toStr(hm["kind"]))
		}
	}
	return kinds
}

// TestAppendHistoryEntry covers the three shapes appendHistoryEntry must handle:
// an inline-empty `history: []` (promoted to a block), an existing `history:`
// block (appended), and no history key at all (a new block appended). Each result
// must re-parse as valid YAML with the new entry present.
func TestAppendHistoryEntry(t *testing.T) {
	entry := "  - kind: note\n    detail: hello\n"

	t.Run("inline-empty promoted to block", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "l.yaml")
		if err := os.WriteFile(p, []byte("spec: x\nhistory: []\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := appendHistoryEntry(p, entry); err != nil {
			t.Fatal(err)
		}
		kinds := historyKinds(t, p)
		if len(kinds) != 1 || kinds[0] != "note" {
			t.Fatalf("promoted history kinds = %v, want [note]", kinds)
		}
	})

	t.Run("existing block appended", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "l.yaml")
		if err := os.WriteFile(p, []byte("spec: x\nhistory:\n  - kind: first\n    a: 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := appendHistoryEntry(p, entry); err != nil {
			t.Fatal(err)
		}
		kinds := historyKinds(t, p)
		if len(kinds) != 2 || kinds[0] != "first" || kinds[1] != "note" {
			t.Fatalf("appended history kinds = %v, want [first note]", kinds)
		}
	})

	t.Run("no history key -> new block", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "l.yaml")
		if err := os.WriteFile(p, []byte("spec: x\ndomain: cli-tool\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := appendHistoryEntry(p, entry); err != nil {
			t.Fatal(err)
		}
		kinds := historyKinds(t, p)
		if len(kinds) != 1 || kinds[0] != "note" {
			t.Fatalf("new-block history kinds = %v, want [note]", kinds)
		}
	})
}

// TestUpdateOraclePin proves the post-repair re-pin: the sha256 on every
// flow-map oracle line for the repaired file (any spacing) is rewritten, while a
// spec_sha256 / manifest_sha256 line (no `file:`) and a non-matching file's pin
// are left byte-for-byte untouched. A ledger with no matching pin is a no-op.
func TestUpdateOraclePin(t *testing.T) {
	const old = "2222222222222222222222222222222222222222222222222222222222222222"
	const neu = "abcabcabcabcabcabcabcabcabcabcabcabcabcabcabcabcabcabcabcabcabcab"
	ledger := "spec_sha256: 1111111111111111111111111111111111111111111111111111111111111111\n" +
		"suite:\n" +
		"  oracles:\n" +
		"    - { file: tdo_test.go, sha256: " + old + " }\n" +
		"  review:\n" +
		"    files:\n" +
		"      - {file: tdo_test.go, sha256: " + old + "}\n" + // tighter spacing
		"      - { file: other_test.go, sha256: " + old + " }\n"

	p := filepath.Join(t.TempDir(), "l.yaml")
	if err := os.WriteFile(p, []byte(ledger), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := updateOraclePin(p, "tdo_test.go", neu); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	got := string(b)
	// both tdo_test.go pins -> new sha; the other file's pin and spec_sha256 intact
	if n := strings.Count(got, "sha256: "+neu) + strings.Count(got, "sha256:"+neu); n != 2 {
		t.Fatalf("expected 2 rewritten tdo_test.go pins, got %d:\n%s", n, got)
	}
	if !strings.Contains(got, "other_test.go, sha256: "+old) {
		t.Errorf("a non-matching file's pin must be untouched:\n%s", got)
	}
	if !strings.Contains(got, "spec_sha256: 1111") {
		t.Errorf("spec_sha256 must be untouched:\n%s", got)
	}

	// no matching oracle entry -> silent no-op, bytes unchanged
	p2 := filepath.Join(t.TempDir(), "l2.yaml")
	if err := os.WriteFile(p2, []byte(ledger), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := updateOraclePin(p2, "nonexistent_test.go", neu); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(p2)
	if string(b2) != ledger {
		t.Errorf("no-match updateOraclePin must leave the ledger byte-identical")
	}
}

// TestRaceTriggered locks the concurrency-operator trigger set shared by check
// (evidence requirement) and build (live re-verification). A concurrency operator
// in ANY intent (mapping OR bare-scalar form) arms it; ordinary operators do not.
func TestRaceTriggered(t *testing.T) {
	mapOp := func(k string) any { return map[string]any{"operators_used": []any{map[string]any{k: "arg"}}} }
	bareOp := func(k string) any { return map[string]any{"operators_used": []any{k}} }

	for _, k := range []string{"merges_responses", "tolerates_partial_failure", "times_out_in"} {
		if !raceTriggered([]any{mapOp(k)}) {
			t.Errorf("mapping operator %q must trigger the race gate", k)
		}
		if !raceTriggered([]any{bareOp(k)}) {
			t.Errorf("bare-scalar operator %q must trigger the race gate", k)
		}
	}

	nonRace := []any{
		map[string]any{"operators_used": []any{
			map[string]any{"produces": "json"},
			"writes_to",
			map[string]any{"exits_with": "0"},
		}},
	}
	if raceTriggered(nonRace) {
		t.Errorf("no concurrency operator present — race gate must NOT trigger")
	}
	if raceTriggered(nil) {
		t.Errorf("empty intents must not trigger the race gate")
	}
	// a non-mapping intent row is tolerated (skipped), not a panic
	if raceTriggered([]any{"junk", 42, mapOp("merges_responses")}) != true {
		t.Errorf("mixed rows: the real concurrency operator must still trigger")
	}
}

// TestRaceStackHasNoDetector locks the stack partition cmdBuild's race block
// relies on to decide whether a `gates.race` identical to `gates.test` is
// legitimate (no separate detector exists) or a silently-disabled race gate
// (a real detector exists and was not pointed at). Go — and any
// empty/unrecognized stack, matching every other stack-aware fallback in this
// driver (langConv, assertReFor) — must NOT be in the no-detector set: a real
// data race behind an identical race/test command must still be caught.
// cmdBuild itself calls os.Exit on refusal, so — like every other build-gate
// behavior in this repo — the end-to-end proof is the shell regression case
// "neg:race-narrated-identical-cmd" in regression/run.sh, not a Go unit test.
func TestRaceStackHasNoDetector(t *testing.T) {
	for _, s := range []string{"rust", "Rust", " python ", "RUBY"} {
		if !raceStackHasNoDetector(s) {
			t.Errorf("raceStackHasNoDetector(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"go", "Go", "", "  ", "unknown-stack"} {
		if raceStackHasNoDetector(s) {
			t.Errorf("raceStackHasNoDetector(%q) = true, want false (go convention)", s)
		}
	}
}
