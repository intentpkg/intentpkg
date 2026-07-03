package main

import (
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
