package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestStackAwareTestConv locks the stack-aware completeness discovery: the Rust
// convention recognizes `fn test_…` declarations, an unknown/empty stack falls
// back to Go, and the Go convention is byte-for-byte what it always was.
func TestStackAwareTestConv(t *testing.T) {
	rs := langConv("rust")
	if rs.ext != ".rs" || rs.prefix != "test_" || rs.bare != "test" {
		t.Fatalf("rust conv wrong: ext=%q prefix=%q bare=%q", rs.ext, rs.prefix, rs.bare)
	}
	rustYes := []string{
		"fn test_rustcli_001_version() {",
		"pub fn test_rustsvc_002_get(){",
		"async fn test_x_003_batch() {",
		"fn test_advisory_x_004_perf() {",
		"pub(crate) fn test_y_005() {",
	}
	for _, l := range rustYes {
		if _, ok := rs.isDecl(strings.TrimSpace(l)); !ok {
			t.Errorf("rust isDecl should match: %q", l)
		}
	}
	rustNo := []string{
		"fn helper_setup() {",      // helper, not an intent test
		"fn main() {",              // not a test
		"let test_value = 1;",      // a binding, not a fn
		"struct Tester {",          // not a fn
		"// fn test_commented() {", // trimmed it starts with '//', so the ^fn anchor misses it
	}
	for _, l := range rustNo {
		if name, ok := rs.isDecl(strings.TrimSpace(l)); ok {
			t.Errorf("rust isDecl should NOT match %q (got %q)", l, name)
		}
	}

	// python: `def test_…(`; ruby: `def test_…` (parens optional)
	py := langConv("python")
	if py.ext != ".py" || py.prefix != "test_" {
		t.Fatalf("python conv wrong: ext=%q prefix=%q", py.ext, py.prefix)
	}
	for _, l := range []string{"def test_pycli_001_version():", "async def test_x_002_get( ):"} {
		if _, ok := py.isDecl(strings.TrimSpace(l)); !ok {
			t.Errorf("python isDecl should match: %q", l)
		}
	}
	if _, ok := py.isDecl("def helper():"); ok {
		t.Errorf("python isDecl should not match a non-test def")
	}
	rb := langConv("ruby")
	if rb.ext != ".rb" || rb.prefix != "test_" {
		t.Fatalf("ruby conv wrong: ext=%q prefix=%q", rb.ext, rb.prefix)
	}
	for _, l := range []string{"def test_rubycli_001_version", "def test_x_002_get()"} {
		if _, ok := rb.isDecl(strings.TrimSpace(l)); !ok {
			t.Errorf("ruby isDecl should match: %q", l)
		}
	}
	if _, ok := rb.isDecl("def helper"); ok {
		t.Errorf("ruby isDecl should not match a non-test def")
	}
	// hash-comment stripper drops commented-out defs
	if strings.Contains(hashStripComments("x = 1  # def test_fake():\n"), "def test_fake") {
		t.Errorf("hashStripComments must drop a # comment containing a def")
	}

	// unknown/empty stack defaults to Go; Go convention unchanged
	for _, lang := range []string{"go", "", "unknown-stack"} {
		g := langConv(lang)
		if g.ext != ".go" || g.prefix != "Test_" || g.bare != "Test" {
			t.Fatalf("default/go conv wrong for %q: ext=%q prefix=%q", lang, g.ext, g.prefix)
		}
		if !g.exempt["TestMain"] {
			t.Errorf("go conv must exempt TestMain")
		}
		if name, ok := g.isDecl("func Test_kv_001_get(t *testing.T) {"); !ok || name != "Test_kv_001_get" {
			t.Errorf("go isDecl: got %q ok=%v", name, ok)
		}
		if _, ok := g.isDecl("func helper(t *testing.T) {"); ok {
			t.Errorf("go isDecl should not match a non-Test func")
		}
	}
}

// TestIsNewFormat pins the format sniff after removing the append-mutated keys:
// `history` / `change_events` / `derivation` (which `repair`/`evolve` bolt onto
// ANY ledger) no longer flip a legacy ledger to new-format; only the structural,
// authored-at-creation keys do.
func TestIsNewFormat(t *testing.T) {
	// append-mutated keys alone must stay LEGACY
	legacy := []map[string]any{
		{"history": []any{}},
		{"history": []any{map[string]any{"kind": "defect_fix"}}, "intents": []any{}},
		{"change_events": []any{}},
		{"derivation": "llm"},
		{"spec": "spec.md", "model": "x", "intents": []any{}}, // sgx-shaped top-level keys
	}
	for _, d := range legacy {
		if isNewFormat(d) {
			t.Errorf("must classify as legacy: %#v", d)
		}
	}
	// structural keys must classify as NEW
	newKeys := []string{"ledger_format", "spec_sha256", "derivation_notice", "suite"}
	for _, k := range newKeys {
		if !isNewFormat(map[string]any{k: "x"}) {
			t.Errorf("key %q must classify as new-format", k)
		}
	}
}

// TestPinCompleteness proves the freeze-pin completeness discovery: every test
// file under the tree that declares an intent test is enumerated, so one that is
// present-but-unpinned is caught. Tests discoverTestFiles directly, then the
// pinned/unpinned set difference the cmdCheck completeness loop computes.
func TestPinCompleteness(t *testing.T) {
	tree := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(tree, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a_test.go", "package e2e\nimport \"testing\"\nfunc Test_x_001_a(t *testing.T){}\n")
	write("b_test.go", "package e2e\nimport \"testing\"\nfunc Test_x_002_b(t *testing.T){}\n")
	write("helper.go", "package e2e\nfunc helper() {}\n") // no Test decl -> not a test file

	conv := langConv("go")
	got := discoverTestFiles(tree, conv)
	if !got["a_test.go"] || !got["b_test.go"] {
		t.Fatalf("discoverTestFiles missed a declared test file: %#v", got)
	}
	if got["helper.go"] {
		t.Errorf("discoverTestFiles must not include a file with no intent-test decl")
	}
	if len(got) != 2 {
		t.Fatalf("discoverTestFiles = %#v, want exactly {a_test.go, b_test.go}", got)
	}

	// the completeness fail path: the ledger pins only a_test.go, so b_test.go must
	// be flagged as unpinned (freeze incomplete).
	pinned := map[string]bool{"a_test.go": true}
	var unpinned []string
	for f := range got {
		if !pinned[f] {
			unpinned = append(unpinned, f)
		}
	}
	sort.Strings(unpinned)
	if len(unpinned) != 1 || unpinned[0] != "b_test.go" {
		t.Fatalf("unpinned test files = %v, want [b_test.go]", unpinned)
	}
}
