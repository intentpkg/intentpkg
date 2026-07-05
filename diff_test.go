package main

import "testing"

// TestAssertPatterns locks the per-stack assertion recognizers the defect valve
// leans on. The load-bearing case is Ruby: the old `\bmust_\b` could never match
// `result.must_equal` (no word boundary after '_'), so an assertion edit on a
// Minitest::Spec suite FAILED OPEN. The bare `\bmust_` matches the family.
func TestAssertPatterns(t *testing.T) {
	cases := []struct {
		stack string
		line  string
		want  bool
	}{
		// ── ruby: the family that regressed ──
		{"ruby", "result.must_equal 42", true},
		{"ruby", "x.must_be_nil", true},
		{"ruby", "_(y).must_equal z", true},
		{"ruby", "assert_equal a, b", true},
		{"ruby", "refute_nil x", true},
		{"ruby", "expect(x).to eq(1)", true},
		// a plain non-assertion binding matches none of the tokens (must_ is
		// intentionally greedy, so we pick a line that carries no must_/assert_/
		// refute_/expect at all — "where reasonable").
		{"ruby", "greeting = build_message()", false},

		// ── go / testify ──
		{"go", `t.Fatalf("got %d want %d", got, want)`, true},
		{"go", "if got != want {", true}, // the want/expected vocabulary
		{"go", "assert.Equal(t, 1, x)", true},
		{"go", "return a + b", false},

		// ── rust ──
		{"rust", "assert_eq!(a, b);", true},
		{"rust", "assert!(cond);", true},
		{"rust", "debug_assert_ne!(a, b);", true},
		{"rust", "let total = a + b;", false},

		// ── python ──
		{"python", "assert x == 1", true},
		{"python", "with pytest.raises(ValueError):", true},
		{"python", "self.assertEqual(a, b)", true},
		{"python", "value = helper()", false},
	}
	for _, c := range cases {
		if got := assertLineRe(c.stack, c.line); got != c.want {
			t.Errorf("assertLineRe(%q, %q) = %v, want %v", c.stack, c.line, got, c.want)
		}
	}

	// empty/unknown stack falls back to Go (byte-for-byte the original behavior)
	if !assertLineRe("", "assert.Equal(t, 1, x)") {
		t.Errorf("empty stack must fall back to Go and match a testify assertion")
	}
	if !assertLineRe("no-such-stack", `t.Errorf("boom")`) {
		t.Errorf("unknown stack must fall back to Go")
	}
}

// TestChangedDiffLines proves the diff is position-sensitive: swapping two
// distinct assertion lines still surfaces at least one ± assertion line (a
// multiset-balanced swap must not read as "no change"), which is exactly what
// lets the defect valve refuse an assertion swap.
func TestChangedDiffLines(t *testing.T) {
	old := []string{"setup()", "assert_equal 1, a", "assert_equal 2, b", "teardown()"}
	neu := []string{"setup()", "assert_equal 2, b", "assert_equal 1, a", "teardown()"}
	changed := changedDiffLines(old, neu)
	if len(changed) == 0 {
		t.Fatalf("a two-line assertion swap must yield ± lines, got none")
	}
	sawAssertion := false
	for _, l := range changed {
		if len(l) == 0 {
			continue
		}
		if l[0] != '+' && l[0] != '-' {
			t.Fatalf("changed line missing +/- prefix: %q", l)
		}
		if assertLineRe("ruby", l[1:]) {
			sawAssertion = true
		}
	}
	if !sawAssertion {
		t.Errorf("expected at least one ± assertion line from the swap, got %v", changed)
	}
}
