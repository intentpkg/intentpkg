//go:build stub

package calc

// Add is the deliberately empty stub: it returns the zero value and implements
// nothing. Selected under `-tags stub`. The stub-baseline check runs the frozen
// suite against exactly this kind of do-nothing implementation; any test that
// still passes against it is vacuous (see skills/test.md, "the stub-baseline check").
func Add(a, b int) int { return 0 }
