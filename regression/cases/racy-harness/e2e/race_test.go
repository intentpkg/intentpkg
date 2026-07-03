// A deliberately racy test harness — the concurrent-code analogue of the
// non-compiling sgx fixture. A static gate (go vet / plain go test) does NOT
// see the data race; only `go test -race` does. The regression suite asserts
// the race gate demonstrably REJECTS this fixture, proving the operator->race
// escalation in domains/operators.md is a real gate and not a narrated one.
//
// Do not "fix" this race: the failure under -race is the point.
package racy_e2e

import (
	"sync"
	"testing"
)

func Test_racy_shared_counter(t *testing.T) {
	counter := 0
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			counter++ // unsynchronized write — the data race
		}()
	}
	wg.Wait()
	_ = counter
}
