package dvswap_e2e

import "testing"

// pick has a **string scaffolding defect: `*p != ""` compares *string to a
// string constant (a compile error — the valve trigger). The two subtests carry
// DISTINCT assertion lines (`want := ...`); a "repair" that SWAPS them is
// multiset-balanced (the same two lines, reordered) but is still an assertion
// change, so the valve must refuse it. Guards against a position-blind check.
func pick(p **string) string {
	if p != nil && *p != "" {
		return **p
	}
	return "none"
}

func Test_dv_functional_001_admin(t *testing.T) {
	s := "admin"
	ps := &s
	pp := &ps
	got := pick(pp)
	want := "admin"
	if got != want {
		t.Fatalf("admin mismatch: got %s", got)
	}
}

func Test_dv_functional_002_guest(t *testing.T) {
	s := "guest"
	ps := &s
	pp := &ps
	got := pick(pp)
	want := "guest"
	if got != want {
		t.Fatalf("guest mismatch: got %s", got)
	}
}
