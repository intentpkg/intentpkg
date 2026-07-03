package dv_e2e

import "testing"

// pick has a **string scaffolding defect: `*p != ""` compares *string to a
// string constant — a compile error. The repaired form derefs twice (`**p`).
func pick(p **string) string {
	if p != nil && *p != "" {
		return **p
	}
	return "none"
}

func Test_dv_functional_001_pick(t *testing.T) {
	s := "x"
	ps := &s
	pp := &ps
	if got := pick(pp); got != "x" {
		t.Fatalf("want x, got %s", got)
	}
}
