package main

import (
	"regexp"
	"strings"
)

// assertPatterns maps a stack to the regex that recognizes an assertion /
// expectation line. The defect valve (`repair`) forbids a repair from touching
// one; the pattern set is per-stack so the control does not FAIL OPEN on a
// non-Go suite — the Go-only tokens never match Rust/Python/Ruby assertions, so
// a single Go regex would silently admit any assertion edit there. The stack is
// read from the ledger's `stack:` (as check.go's langConv does); an unknown or
// empty stack falls back to Go, preserving the original behavior byte-for-byte.
var assertPatterns = map[string]*regexp.Regexp{
	// Go / testify: t.Errorf/t.Fatalf, the want/expected vocabulary, assert.<x>.
	// Unchanged from the original single-stack regex.
	"go": regexp.MustCompile(`t\.Errorf?|t\.Fatalf?|\bwant\b|\bexpected\b|assert\.`),
	// Rust: assert!/assert_eq!/assert_ne! and the debug_assert* family.
	"rust": regexp.MustCompile(`assert!|assert_eq!|assert_ne!|debug_assert`),
	// Python: a bare `assert `, pytest.raises, and unittest self.assert*/self.fail.
	"python": regexp.MustCompile(`\bassert |pytest\.raises|self\.assert|self\.fail`),
	// Ruby: minitest assert_*/refute_*, RSpec expect, Minitest::Spec must_*.
	// `must_` has NO trailing \b: '_' is a word char, so \bmust_\b could never
	// match `result.must_equal` (there is no word boundary after '_'); the bare
	// \bmust_ matches the whole must_equal / must_be_nil expectation family.
	"ruby": regexp.MustCompile(`assert_|refute_|\bexpect\b|\bmust_`),
}

// assertReFor returns the assertion pattern for a stack. Empty/unknown -> Go, so
// a legacy ledger with no `stack:` behaves exactly as before.
func assertReFor(stack string) *regexp.Regexp {
	stack = strings.ToLower(strings.TrimSpace(stack))
	if re, ok := assertPatterns[stack]; ok {
		return re
	}
	return assertPatterns["go"]
}

// assertLineRe reports whether a line looks like an assertion under the given
// stack's pattern (empty/unknown stack -> Go).
func assertLineRe(stack, s string) bool { return assertReFor(stack).MatchString(s) }

// changedDiffLines returns the differing lines of an LCS diff, each prefixed
// with '-' (only in old) or '+' (only in new), in diff order — the +/- lines a
// unified diff emits, used for the assertion-preservation control and the
// changed-line count. (The Python uses difflib.unified_diff and inspects the
// same +/- lines; an LCS diff captures every genuinely changed line.)
func changedDiffLines(oldLines, newLines []string) []string {
	m, n := len(oldLines), len(newLines)
	lcs := make([][]int, m+1)
	for i := range lcs {
		lcs[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	var out []string
	i, j := 0, 0
	for i < m && j < n {
		switch {
		case oldLines[i] == newLines[j]:
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			out = append(out, "-"+oldLines[i])
			i++
		default:
			out = append(out, "+"+newLines[j])
			j++
		}
	}
	for ; i < m; i++ {
		out = append(out, "-"+oldLines[i])
	}
	for ; j < n; j++ {
		out = append(out, "+"+newLines[j])
	}
	return out
}
