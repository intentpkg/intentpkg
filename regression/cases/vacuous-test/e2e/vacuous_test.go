// A vacuous-test fixture — the test-quality analogue of racy-harness and the
// non-compiling test-review-rejects-broken fixture. The stub-baseline check
// (skills/test.md, "the stub-baseline check") runs the frozen suite against a
// deliberately empty implementation; ANY test that still passes against that
// stub is vacuous and must block `ready`. This fixture pins that signal
// mechanically: the `stub` build tag swaps in an empty Add (returns 0).
//
//   - Test_vacuous_add PASSES against the stub — it asserts nothing the empty
//     impl could violate. Its passing under `-tags stub` is THE ESCAPE the
//     stub-baseline must flag. Do NOT "strengthen" it: the weak assertion is the
//     point, exactly as the data race is the point in racy-harness.
//   - Test_real_add FAILS against the stub and passes against the real impl —
//     the discriminator a non-vacuous test provides.
//
// regression/run.sh asserts: vacuous passes on the stub, real fails on the stub,
// and both pass against the real impl (the suite is itself satisfiable).
package vacuous_e2e

import (
	"testing"

	calc "example.com/vacuous"
)

// vacuous: calls Add but ignores the result, so the empty stub (Add → 0) cannot
// make it fail. Passes against the stub AND the real impl — proves nothing.
func Test_vacuous_add(t *testing.T) {
	_ = calc.Add(2, 3) // result discarded — the vacuous assertion
}

// real: pins the behavioral sentence "Add returns the sum of its arguments".
// 0 != 5 against the stub (fails), 2+3 == 5 against the real impl (passes).
func Test_real_add(t *testing.T) {
	if got := calc.Add(2, 3); got != 5 {
		t.Fatalf("Add(2, 3) = %d, want 5", got)
	}
}
