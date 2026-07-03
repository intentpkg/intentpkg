// This is a DELIBERATELY BROKEN frozen test suite — the regression encoding of
// the sgx-trial failure (trials/sgx/ITERATE-REPORT.md): a type-arity bug in a
// test helper that makes the package fail `go vet` / `go build`.
//
// The skill-QA contract: test-review's compile_gate MUST run `go vet ./e2e/...`
// here, see it FAIL, and therefore emit `assessment: not_ready`. If a future
// edit to test-review.md ever lets this pass as `ready`, this case catches the
// regression. run.sh asserts `go vet` exits non-zero on this file.
package broken_e2e

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// BUG (same shape as sgx pagination_test.go): declared **string, body derefs
// once (*string), caller passes *string. Three diagnostics, one arity error.
func twoPageHandler(baseURLPtr **string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if *baseURLPtr != "" { // mismatched types *string and untyped string
			w.Header().Set("X-Next", *baseURLPtr+r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}
}

func Test_broken_pagination(t *testing.T) {
	serverURL := ""
	srv := httptest.NewServer(twoPageHandler(&serverURL)) // *string passed where **string expected
	defer srv.Close()
	serverURL = srv.URL
	if _, err := http.Get(srv.URL); err != nil {
		t.Fatalf("get: %v", err)
	}
}
