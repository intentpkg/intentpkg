// Package main implements the httpd key/value JSON API service.
// Auth token is read from HTTPD_TOKEN env var (never hardcoded).
// Port is read from PORT env var; empty or "0" selects a free port.
// Prints "LISTENING <host:port>" to stdout, then serves.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// store is the in-memory key/value store, guarded by a RWMutex for
// concurrent access (race-clean under -race).
var (
	storeMu sync.RWMutex
	store   = make(map[string]string)
)

// token is the bearer token read from the environment at startup.
var token string

func main() {
	token = os.Getenv("HTTPD_TOKEN")

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", handleHealthz)
	mux.HandleFunc("/kv/", handleKV)
	mux.HandleFunc("/batch", handleBatch)
	mux.HandleFunc("/slow", requireAuth(handleSlow))
	// catch-all 404
	mux.HandleFunc("/", handleNotFound)

	// Wrap in TimeoutHandler for the 1-second per-request budget (times_out_in).
	handler := http.TimeoutHandler(mux, 1*time.Second, `{"error":"timeout"}`)

	port := os.Getenv("PORT")
	if port == "" || port == "0" {
		port = "0"
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("LISTENING " + ln.Addr().String())

	srv := &http.Server{Handler: handler}
	if err := srv.Serve(ln); err != nil {
		fmt.Fprintf(os.Stderr, "serve: %v\n", err)
		os.Exit(1)
	}
}

// writeJSON writes a JSON object body with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, `{"error":"internal"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(b) //nolint:errcheck
}

// checkAuth validates the Authorization: Bearer <token> header.
// Returns true if authenticated; on failure it writes 401 and returns false.
func checkAuth(w http.ResponseWriter, r *http.Request) bool {
	auth := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return false
	}
	provided := strings.TrimPrefix(auth, prefix)
	if provided != token {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return false
	}
	return true
}

// requireAuth wraps a HandlerFunc so it is auth-gated.
func requireAuth(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !checkAuth(w, r) {
			return
		}
		fn(w, r)
	}
}

// handleHealthz is the only public route: GET /healthz -> 200 {"status":"ok"}.
func handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleKV dispatches PUT /kv/{key}, GET /kv/{key}, DELETE /kv/{key}.
// All are auth-protected.
func handleKV(w http.ResponseWriter, r *http.Request) {
	// Strip "/kv/" prefix to get the key.
	key := strings.TrimPrefix(r.URL.Path, "/kv/")
	if key == "" || key == r.URL.Path {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}

	if !checkAuth(w, r) {
		return
	}

	switch r.Method {
	case http.MethodPut:
		var body struct {
			Value string `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
			return
		}
		storeMu.Lock()
		store[key] = body.Value
		storeMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"key": key, "value": body.Value})

	case http.MethodGet:
		storeMu.RLock()
		val, ok := store[key]
		storeMu.RUnlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"key": key, "value": val})

	case http.MethodDelete:
		storeMu.Lock()
		_, ok := store[key]
		if ok {
			delete(store, key)
		}
		storeMu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"key":     key,
			"deleted": true,
			"warning": "irreversible",
		})

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// handleBatch handles POST /batch: fans out concurrent reads for each key,
// merges into results (null for absent keys).
func handleBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !checkAuth(w, r) {
		return
	}

	var body struct {
		Keys []string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}

	type result struct {
		key string
		val *string
	}

	ch := make(chan result, len(body.Keys))
	for _, k := range body.Keys {
		k := k
		go func() {
			storeMu.RLock()
			v, ok := store[k]
			storeMu.RUnlock()
			if ok {
				ch <- result{key: k, val: &v}
			} else {
				ch <- result{key: k, val: nil}
			}
		}()
	}

	// results as map[string]any — null for absent keys.
	results := make(map[string]any, len(body.Keys))
	for range body.Keys {
		r := <-ch
		if r.val != nil {
			results[r.key] = *r.val
		} else {
			results[r.key] = nil
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// handleSlow handles GET /slow?ms=N: sleeps N milliseconds then responds 200.
// The outer TimeoutHandler cuts it off at 1s with 503.
func handleSlow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	msStr := r.URL.Query().Get("ms")
	ms, _ := strconv.Atoi(msStr)
	if ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleNotFound responds 404 for any path the router does not register.
func handleNotFound(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
}
