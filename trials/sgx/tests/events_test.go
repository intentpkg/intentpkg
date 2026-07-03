package sgxtest

// events_test.go — method+path + flags intents for the events group.
//
// covers method+path: sgx-functional-065 (list, with default limit=50
// and NO auto-pagination — the exception to the global default),
// 066 (get by name), 067 (metrics by name).
// covers flags: sgx-functional-083 (list — --since/--until/--limit).
//
// every method+path intent carries requires_auth(api_key_header) +
// produces(json).

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

// Test_sgx_functional_065_events_list_method_path —
// requires_auth(api_key_header), produces(json).
// special: events list does NOT auto-paginate; should issue exactly 1 GET.
func Test_sgx_functional_065_events_list_method_path(t *testing.T) {
	var callCount atomic.Int32
	cap := &routeCapturer{}
	srv := fakeStatsigServer(t, func(w http.ResponseWriter, r *http.Request) {
		callCount.Add(1)
		cap.record(r.Method, r.URL.Path)
		if r.Header.Get("STATSIG-API-KEY") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// return a body that DOES include a nextPage to verify sgx does
		// NOT auto-follow it for events list.
		_, _ = w.Write([]byte(`{"data":[{"name":"ev1","date":"2026-01-01","count":1}],"pagination":{"nextPage":"` + r.Host + `/console/v1/events?page=2"}}`))
	})

	_, cfgEnv := withTempConfigDir(t)
	env := map[string]string{"STATSIG_API_KEY": "valid-key", "SGX_BASE_URL": srv.URL}
	for k, v := range cfgEnv {
		env[k] = v
	}

	got := run(t, []string{"events", "list"}, env, nil)
	assertExit(t, got, 0)
	assertSuccessEnvelope(t, got, "events.list")

	if callCount.Load() != 1 {
		t.Errorf("intent sgx-functional-065: events list must NOT auto-paginate, got %d calls",
			callCount.Load())
	}

	// confirm the endpoint hit was /console/v1/events.
	routes := cap.snapshot()
	found := false
	for _, r := range routes {
		if strings.HasPrefix(r, "GET /console/v1/events") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("intent sgx-functional-065: expected GET /console/v1/events, got %v", routes)
	}
}

// Test_sgx_functional_066_events_get_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_066_events_get_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-066",
		[]string{"events", "get", "checkout_completed"},
		"events.get", "/console/v1/events/checkout_completed")
}

// Test_sgx_functional_067_events_metrics_method_path —
// requires_auth(api_key_header), produces(json).
func Test_sgx_functional_067_events_metrics_method_path(t *testing.T) {
	runMethodPath(t, "sgx-functional-067",
		[]string{"events", "metrics", "checkout_completed"},
		"events.metrics", "/console/v1/events/checkout_completed/metrics")
}

// Test_sgx_functional_083_events_list_flags — operator: exits_with(3).
func Test_sgx_functional_083_events_list_flags(t *testing.T) {
	wantFlags := []string{"--since", "--until", "--limit"}
	runFlagInHelp(t, "sgx-functional-083",
		[]string{"events", "list", "--help"}, wantFlags)
	runUnknownFlag(t, "sgx-functional-083",
		[]string{"events", "list", "--this-flag-does-not-exist"})
}
