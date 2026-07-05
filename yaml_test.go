package main

// Conformance tests for the YAML-subset parser and the manifest renderer — a
// direct port of tests/test_driver.py (the Python driver's conformance spec),
// PLUS a differential cell: parse three real frozen ledgers, render the
// manifest, and assert the sha256 reproduces each pinned manifest_sha256
// byte-for-byte. If the parser or renderer diverges from Python by even one
// byte, the differential cell fails.

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func mustParseMap(t *testing.T, s string) map[string]any {
	t.Helper()
	d, err := parseYAML(s)
	if err != nil {
		t.Fatalf("parseYAML(%q) error: %v", s, err)
	}
	m, ok := d.(map[string]any)
	if !ok {
		t.Fatalf("parseYAML(%q) = %T, want map", s, d)
	}
	return m
}

// FuzzParseYAML asserts the YAML-subset parser NEVER panics on arbitrary input —
// an error return is the correct fail-closed outcome, a panic is not. The seed
// corpus runs as part of `go test`; run `go test -run=x -fuzz=FuzzParseYAML` to
// explore. It does not assert a particular parse — only the no-panic contract.
func FuzzParseYAML(f *testing.F) {
	for _, s := range []string{
		"",
		"a: b",
		"intents:\n- id: x\n  description: d",
		"output: |\n  line one\n  line two\nnext: x",
		"k: [a, b]",
		"m: {x: 1, y: 2}",
		"a:\n\tb: 1",            // tab in indentation -> error (must not panic)
		"- 1\n- 2\n- {a: b}",    // top-level sequence
		"\"a:b\": 1",            // quoted key with colon
		"evidence: |\n  # kept", // block scalar with a hash line
		":",                     // degenerate
		"   ",                   // whitespace only
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		_, _ = parseYAML(input) // must not panic; err is an acceptable outcome
	})
}

func TestPartitionKey(t *testing.T) {
	if k, r, ok := partitionKey("a: b"); !ok || k != "a" || r != " b" {
		t.Fatalf("plain: %q %q %v", k, r, ok)
	}
	if k, r, ok := partitionKey(`"x:y": z`); !ok || k != `"x:y"` || r != " z" {
		t.Fatalf("quoted key with colon: %q %q %v", k, r, ok)
	}
	if k, r, ok := partitionKey("k: [a, b]"); !ok || k != "k" || strings.TrimSpace(r) != "[a, b]" {
		t.Fatalf("colon inside brackets: %q %q %v", k, r, ok)
	}
	if _, _, ok := partitionKey("nocolon"); ok {
		t.Fatalf("no top-level colon should be false")
	}
}

func TestParseYamlScalars(t *testing.T) {
	d := mustParseMap(t, "a: true\nb: false")
	if d["a"] != true || d["b"] != false {
		t.Fatalf("bool coercion: %#v", d)
	}

	d = mustParseMap(t, "a: \"true\"\nb: \"null\"")
	if d["a"] != "true" || d["b"] != "null" {
		t.Fatalf("quoted bool stays string: %#v", d)
	}

	d = mustParseMap(t, "interpretation_dependent: false")
	if pyTruthy(d["interpretation_dependent"]) {
		t.Fatalf("false must be falsey, got %#v", d["interpretation_dependent"])
	}

	d = mustParseMap(t, `"a:b": 1`)
	if _, bad := d[`"a`]; bad {
		t.Fatalf("quoted key was mis-split: %#v", d)
	}
	if _, ok := d["a:b"]; !ok {
		t.Fatalf("quoted key missing: %#v", d)
	}
}

func TestParseYamlStructure(t *testing.T) {
	d := mustParseMap(t, "intents:\n- id: a\n  description: d\n- id: b\n  description: e")
	intents, ok := d["intents"].([]any)
	if !ok || len(intents) != 2 {
		t.Fatalf("same-indent sequence under key: %#v", d["intents"])
	}
	if !reflect.DeepEqual(intents[0], map[string]any{"id": "a", "description": "d"}) {
		t.Fatalf("seq[0] = %#v", intents[0])
	}

	d = mustParseMap(t, "intents:\n  - id: a\n    description: d")
	if !reflect.DeepEqual(d["intents"], []any{map[string]any{"id": "a", "description": "d"}}) {
		t.Fatalf("deeper-indent sequence: %#v", d["intents"])
	}

	d = mustParseMap(t, "oracles:\n  - {file: nf_test.go, sha256: abc123}")
	if !reflect.DeepEqual(d["oracles"], []any{map[string]any{"file": "nf_test.go", "sha256": "abc123"}}) {
		t.Fatalf("flow-map oracle pin: %#v", d["oracles"])
	}

	d = mustParseMap(t, "source_fields: [a, b, c]")
	if !reflect.DeepEqual(d["source_fields"], []any{"a", "b", "c"}) {
		t.Fatalf("flow list: %#v", d["source_fields"])
	}

	d = mustParseMap(t, "assumptions:\n  - \"warning: irreversible, no prompt\"")
	if !reflect.DeepEqual(d["assumptions"], []any{"warning: irreversible, no prompt"}) {
		t.Fatalf("quoted scalar seq item with colon: %#v", d["assumptions"])
	}

	d = mustParseMap(t, "operators_used:\n  - responds_with: 200")
	if !reflect.DeepEqual(d["operators_used"], []any{map[string]any{"responds_with": "200"}}) {
		t.Fatalf("inline mapping seq item: %#v", d["operators_used"])
	}

	d = mustParseMap(t, "output: |\n  line one\n  line two\nnext: x")
	out, _ := d["output"].(string)
	if !strings.Contains(out, "line one") || !strings.Contains(out, "line two") {
		t.Fatalf("block scalar captured: %#v", d["output"])
	}
	if d["next"] != "x" {
		t.Fatalf("key after block scalar: %#v", d["next"])
	}

	if _, err := parseYAML("a:\n\tb: 1"); err == nil {
		t.Fatalf("tab in indentation must fail closed")
	}
}

func TestStripInlineComment(t *testing.T) {
	// unit: the strip rule itself
	cases := []struct{ in, want string }{
		{"ready  # approved by X", "ready"},
		{"ready # one space", "ready"},
		{"a#b", "a#b"}, // no leading space — not a comment (id/fragment)
		{"http://x/y#frag", "http://x/y#frag"},
		{`"a # b"  # c`, `"a # b"`},                               // '#' inside quotes preserved; trailing comment stripped
		{"[a, b]  # c", "[a, b]"},                                 // flow list: trailing comment stripped, contents kept
		{`{reason: "no ## data"}  # c`, `{reason: "no ## data"}`}, // '#' inside flow+quotes preserved
		{"# whole line is a comment", ""},
		{"value", "value"},
		{"isn't ready # x", "isn't ready"},                       // apostrophe mid-word does not open a quote
		{"a 'quoted # hash' tail # c", "a 'quoted # hash' tail"}, // real quote opens (after space)
	}
	for _, c := range cases {
		if got := stripInlineComment(c.in); got != c.want {
			t.Errorf("stripInlineComment(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	// end-to-end: a load-bearing scalar with a hand-written inline comment must
	// parse to the clean value, not "ready  # ...", so a gate/ratchet still bites.
	d := mustParseMap(t, "verdict: ready  # approved 2026-06-20\nmanifest_sha256: abc123 # pinned")
	if d["verdict"] != "ready" {
		t.Fatalf("inline comment leaked into verdict: %#v", d["verdict"])
	}
	if d["manifest_sha256"] != "abc123" {
		t.Fatalf("inline comment leaked into sha: %#v", d["manifest_sha256"])
	}

	// flow list value keeps its elements with a trailing comment present
	d = mustParseMap(t, "source_fields: [a, b, c]  # the three keys")
	if !reflect.DeepEqual(d["source_fields"], []any{"a", "b", "c"}) {
		t.Fatalf("flow list with trailing comment: %#v", d["source_fields"])
	}

	// a block scalar's '#' lines are literal, never stripped
	d = mustParseMap(t, "output: |\n  step one # not a comment\n  step two\nnext: x")
	if out, _ := d["output"].(string); !strings.Contains(out, "step one # not a comment") {
		t.Fatalf("block scalar '#' was wrongly stripped: %#v", d["output"])
	}

	// a FULL-LINE '#'-leading line and a bare '...'/'---' document marker that sit
	// INSIDE a block scalar body are pasted evidence, not comments/markers — the
	// block-scalar-aware preprocessor must preserve them verbatim (the fail-open
	// this fixes silently dropped them, corrupting the captured scalar).
	d = mustParseMap(t, "evidence: |\n  before\n  # a hash-leading evidence line\n  ...\n  ---\n  after\nnext: x")
	ev, _ := d["evidence"].(string)
	for _, want := range []string{"before", "# a hash-leading evidence line", "...", "---", "after"} {
		if !strings.Contains(ev, want) {
			t.Fatalf("block scalar dropped %q from pasted evidence: %#v", want, d["evidence"])
		}
	}
	if d["next"] != "x" {
		t.Fatalf("key after evidence block scalar not parsed: %#v", d["next"])
	}
	// a top-level '#' comment that TERMINATES a block scalar (indent <= opener) is
	// still a real comment and must be dropped, not folded into the scalar.
	d = mustParseMap(t, "evidence: |\n  body line\n# real comment terminates it\nnext: y")
	if ev, _ := d["evidence"].(string); strings.Contains(ev, "real comment") {
		t.Fatalf("a terminating top-level comment leaked into the block scalar: %#v", d["evidence"])
	}
	if d["next"] != "y" {
		t.Fatalf("key after terminated block scalar not parsed: %#v", d["next"])
	}

	// a block scalar as an inline sequence-item field ('- key: |') keeps its
	// '#'-leading body lines too (the +2 key-column path).
	d = mustParseMap(t, "history:\n  - kind: note\n    evidence: |\n      out\n      # kept\n    date: null")
	hist, _ := d["history"].([]any)
	if len(hist) != 1 {
		t.Fatalf("history seq item not parsed: %#v", d["history"])
	}
	if hm, _ := hist[0].(map[string]any); hm != nil {
		if ev, _ := hm["evidence"].(string); !strings.Contains(ev, "# kept") {
			t.Fatalf("seq-item block scalar dropped its '#' body line: %#v", hm["evidence"])
		}
	}

	// a quoted scalar that merely contains '#' keeps it
	d = mustParseMap(t, `naming: "Test_<id>_<slug>"   # convention`)
	if d["naming"] != "Test_<id>_<slug>" {
		t.Fatalf("quoted value mangled by comment strip: %#v", d["naming"])
	}
}

func sampleIntents() []any {
	return []any{
		map[string]any{"id": "x-001", "description": "does a", "tier": "required", "interpretation_dependent": false},
		map[string]any{"id": "x-002", "description": "does b", "tier": "required", "interpretation_dependent": true},
	}
}

func TestRenderManifest(t *testing.T) {
	out := renderManifest(sampleIntents())
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if strings.Contains(lines[0], "interpretation-dependent") {
		t.Fatalf("badge on a false intent: %q", lines[0])
	}
	if !strings.Contains(lines[1], "interpretation-dependent") {
		t.Fatalf("no badge on a true intent: %q", lines[1])
	}
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("manifest must end with a trailing newline")
	}
	if strings.Index(out, "x-001") > strings.Index(out, "x-002") {
		t.Fatalf("ledger order not preserved")
	}

	a := renderManifest(sampleIntents())
	b := renderManifest(sampleIntents())
	if a != b || sha256Text(a) != sha256Text(b) {
		t.Fatalf("render not deterministic")
	}

	// end-to-end: a parsed ledger snippet with unquoted false must not get a badge
	d := mustParseMap(t,
		"intents:\n"+
			"- id: x-001\n  description: d\n  tier: required\n  interpretation_dependent: false\n"+
			"- id: x-002\n  description: e\n  tier: required\n  interpretation_dependent: true")
	out = renderManifest(d["intents"].([]any))
	if strings.Count(out, "interpretation-dependent") != 1 {
		t.Fatalf("parsed-bool badge count = %d, want 1:\n%s", strings.Count(out, "interpretation-dependent"), out)
	}
}

const docSample = "# t\n\n## one\nalpha\n\n## two\nbeta\n"

func TestSectionHelpers(t *testing.T) {
	if !strings.Contains(sectionSlice(docSample, "## one"), "alpha") ||
		strings.Contains(sectionSlice(docSample, "## one"), "beta") {
		t.Fatalf("section_slice: %q", sectionSlice(docSample, "## one"))
	}
	out := stripSection(docSample, "## one")
	if strings.Contains(out, "alpha") || !strings.Contains(out, "beta") {
		t.Fatalf("strip_section: %q", out)
	}
	if sectionSlice(docSample, "## nope") != "" {
		t.Fatalf("missing section should be empty")
	}
}

// TestManifestReproducesFrozenOracle is the differential conformance gate: for
// each real frozen ledger, the Go parser + renderer must reproduce the pinned
// manifest_sha256 byte-for-byte (and agree with the value the ledger itself
// pins under suite.freeze). Runs from the package dir (repo root).
func TestManifestReproducesFrozenOracle(t *testing.T) {
	cells := []struct{ ledger, want string }{
		{"trials/tdo/tests/intent-map.yaml", "73ef3d9fc5cf4ba574bb1424dba2ac0d059fdfff8f4b2d8124ebe2e4aa07ff39"},
		{"trials/httpd/tests/intent-map.yaml", "08d72e712ace42f353021edeec01eab04fbd3ad507d3ee8220fb834f43c30267"},
		{"trials/mcpcalc/tests/intent-map.yaml", "346954f1d93f68cb185b1f97bc2018ba5114c872dcb45acc7fe41918283f6de7"},
	}
	for _, c := range cells {
		b, err := os.ReadFile(c.ledger)
		if err != nil {
			t.Fatalf("read %s: %v", c.ledger, err)
		}
		data, err := parseYAML(string(b))
		if err != nil {
			t.Fatalf("parse %s: %v", c.ledger, err)
		}
		m, ok := data.(map[string]any)
		if !ok {
			t.Fatalf("%s: top level is not a mapping", c.ledger)
		}
		intents, _ := m["intents"].([]any)
		got := sha256Text(renderManifest(intents))
		if got != c.want {
			t.Errorf("%s: rendered manifest sha256 = %s, want pinned %s", c.ledger, got, c.want)
		}
		if suite, ok := m["suite"].(map[string]any); ok {
			if fr, ok := suite["freeze"].(map[string]any); ok {
				if pin, ok := fr["manifest_sha256"].(string); ok && pin != got {
					t.Errorf("%s: rendered %s != ledger-pinned %s", c.ledger, got, pin)
				}
			}
		}
	}
}
