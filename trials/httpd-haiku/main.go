package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// kvStore holds the in-memory key-value data with a mutex for safe concurrent access
type kvStore struct {
	mu   sync.RWMutex
	data map[string]string
}

var (
	store kvStore
	token string
)

func main() {
	// Initialize the store
	store.data = make(map[string]string)

	// Read configuration from environment
	port := os.Getenv("PORT")
	if port == "" || port == "0" {
		port = "0" // Let the OS choose a free port
	}
	token = os.Getenv("HTTPD_TOKEN")

	// Create a listener on localhost
	listener, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}
	defer listener.Close()

	// Print the listening address
	fmt.Printf("LISTENING %s\n", listener.Addr().String())

	// Set up routes
	mux := http.NewServeMux()

	// Unprotected route
	mux.HandleFunc("GET /healthz", handleHealthz)

	// Protected routes wrapped with auth middleware
	mux.HandleFunc("PUT /kv/{key}", withAuth(handlePutKV))
	mux.HandleFunc("GET /kv/{key}", withAuth(handleGetKV))
	mux.HandleFunc("DELETE /kv/{key}", withAuth(handleDeleteKV))
	mux.HandleFunc("POST /batch", withAuth(handleBatch))
	mux.HandleFunc("GET /slow", withAuth(handleSlow))

	// Catch-all for unknown routes
	mux.HandleFunc("/", handleNotFound)

	// Wrap all handlers with the 1-second timeout
	server := &http.Server{
		Handler: http.TimeoutHandler(mux, 1*time.Second, ""),
	}

	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

// withAuth is middleware that checks the Authorization header
func withAuth(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if !isValidAuth(authHeader) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
			return
		}
		handler(w, r)
	}
}

// isValidAuth checks if the Authorization header is valid (Bearer token)
func isValidAuth(authHeader string) bool {
	if authHeader == "" {
		return false
	}
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || parts[0] != "Bearer" {
		return false
	}
	return parts[1] == token
}

// handleHealthz handles GET /healthz
func handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// handlePutKV handles PUT /kv/{key}
func handlePutKV(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")

	var payload struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid request"})
		return
	}

	store.mu.Lock()
	store.data[key] = payload.Value
	store.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"key":   key,
		"value": payload.Value,
	})
}

// handleGetKV handles GET /kv/{key}
func handleGetKV(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")

	store.mu.RLock()
	value, exists := store.data[key]
	store.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")

	if !exists {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "not found"})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"key":   key,
		"value": value,
	})
}

// handleDeleteKV handles DELETE /kv/{key}
func handleDeleteKV(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")

	store.mu.Lock()
	_, exists := store.data[key]
	if exists {
		delete(store.data, key)
	}
	store.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")

	if !exists {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "not found"})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"key":     key,
		"deleted": true,
		"warning": "irreversible",
	})
}

// handleBatch handles POST /batch (concurrent key reads)
func handleBatch(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Keys []string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid request"})
		return
	}

	// Fan out concurrent reads
	results := make(map[string]interface{})
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, key := range payload.Keys {
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			store.mu.RLock()
			value, exists := store.data[k]
			store.mu.RUnlock()

			mu.Lock()
			if exists {
				results[k] = value
			} else {
				results[k] = nil
			}
			mu.Unlock()
		}(key)
	}

	wg.Wait()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"results": results,
	})
}

// handleSlow handles GET /slow with a sleep parameter
func handleSlow(w http.ResponseWriter, r *http.Request) {
	msStr := r.URL.Query().Get("ms")
	ms, err := strconv.Atoi(msStr)
	if err != nil {
		ms = 0
	}

	time.Sleep(time.Duration(ms) * time.Millisecond)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// handleNotFound handles unknown routes
func handleNotFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	json.NewEncoder(w).Encode(map[string]string{"error": "not found"})
}
