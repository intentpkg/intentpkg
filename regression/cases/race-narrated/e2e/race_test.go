// A NEGATIVE fixture: a new-format ledger whose review block NARRATES a clean
// race gate (exit_status: 0 with pasted "ok" output) — a LIE. The e2e test
// below contains a REAL data race: it passes plain `go test` (so the narrated
// behavioral gate is honest) but FAILS `go test -race`. `intentpkg build` must
// NOT trust the narrated race_gate.exit_status; it re-executes -race LIVE and
// refuses the build. The regression suite asserts the refusal names the "race
// gate" — proving the headline fix: a triggered race gate is always re-run.
//
// Do not "fix" this race: the failure under -race is the point.
package racenarrated_e2e

import (
	"sync"
	"testing"
)

// Test_rn_functional_001_merges concurrently "merges" N per-key results into a
// single shared accumulator with no synchronization — a classic unsynchronized
// read-modify-write data race. Plain `go test` sees a deterministic pass (Go's
// runtime does not flag an int race); only `go test -race` reports it and exits
// non-zero. The ledger intent uses merges_responses, so the race gate is armed.
func Test_rn_functional_001_merges(t *testing.T) {
	merged := 0
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			merged++ // unsynchronized write — the data race the race gate must catch
		}()
	}
	wg.Wait()
	_ = merged
}
