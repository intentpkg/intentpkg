package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

// ---------------------------------------------------------------------------
// Data model
// ---------------------------------------------------------------------------

type user struct {
	username string
	password string // stored plaintext per spec (no crypto requirement stated)
}

type note struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// ---------------------------------------------------------------------------
// In-memory store
// ---------------------------------------------------------------------------

type store struct {
	mu      sync.RWMutex
	users   map[string]*user  // username → user
	tokens  map[string]string // token → username
	notes   map[string][]note // username → notes
	noteSeq atomic.Uint64
}

func newStore() *store {
	return &store{
		users:  make(map[string]*user),
		tokens: make(map[string]string),
		notes:  make(map[string][]note),
	}
}

func (s *store) register(username, password string) (conflict bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.users[username]; exists {
		return true
	}
	s.users[username] = &user{username: username, password: password}
	s.notes[username] = []note{}
	return false
}

func (s *store) login(username, password string) (token string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, exists := s.users[username]
	if !exists || u.password != password {
		return "", false
	}
	// Generate a random token.
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	token = hex.EncodeToString(b)
	s.tokens[token] = username
	return token, true
}

func (s *store) userForToken(token string) (username string, ok bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	username, ok = s.tokens[token]
	return
}

func (s *store) listNotes(username string) []note {
	s.mu.RLock()
	defer s.mu.RUnlock()
	notes := s.notes[username]
	// Return a copy to avoid data races.
	out := make([]note, len(notes))
	copy(out, notes)
	return out
}

func (s *store) createNote(username, text string) note {
	id := fmt.Sprintf("%d", s.noteSeq.Add(1))
	n := note{ID: id, Text: text}
	s.mu.Lock()
	s.notes[username] = append(s.notes[username], n)
	s.mu.Unlock()
	return n
}

// ---------------------------------------------------------------------------
// JSON helpers
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// ---------------------------------------------------------------------------
// Auth middleware
// ---------------------------------------------------------------------------

func bearerToken(r *http.Request) string {
	hdr := r.Header.Get("Authorization")
	if !strings.HasPrefix(hdr, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(hdr, "Bearer ")
}

func requireAuth(s *store, next func(w http.ResponseWriter, r *http.Request, username string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "missing or invalid token")
			return
		}
		username, ok := s.userForToken(token)
		if !ok {
			writeError(w, http.StatusUnauthorized, "missing or invalid token")
			return
		}
		next(w, r, username)
	}
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

func handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func handleRegister(s *store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if strings.TrimSpace(body.Username) == "" || strings.TrimSpace(body.Password) == "" {
			writeError(w, http.StatusBadRequest, "username and password are required")
			return
		}
		if conflict := s.register(body.Username, body.Password); conflict {
			writeError(w, http.StatusConflict, "username already exists")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"username": body.Username})
	}
}

func handleLogin(s *store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if strings.TrimSpace(body.Username) == "" || strings.TrimSpace(body.Password) == "" {
			writeError(w, http.StatusBadRequest, "username and password are required")
			return
		}
		token, ok := s.login(body.Username, body.Password)
		if !ok {
			writeError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"token": token})
	}
}

func handleListNotes(s *store) func(w http.ResponseWriter, r *http.Request, username string) {
	return func(w http.ResponseWriter, r *http.Request, username string) {
		notes := s.listNotes(username)
		writeJSON(w, http.StatusOK, notes)
	}
}

func handleCreateNote(s *store) func(w http.ResponseWriter, r *http.Request, username string) {
	return func(w http.ResponseWriter, r *http.Request, username string) {
		var body struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid JSON")
			return
		}
		if strings.TrimSpace(body.Text) == "" {
			writeError(w, http.StatusUnprocessableEntity, "text is required and must be non-empty")
			return
		}
		n := s.createNote(username, body.Text)
		writeJSON(w, http.StatusCreated, n)
	}
}

// ---------------------------------------------------------------------------
// Router
// ---------------------------------------------------------------------------

func buildMux(s *store) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		handleHealth(w, r)
	})

	mux.HandleFunc("/register", handleRegister(s))
	mux.HandleFunc("/login", handleLogin(s))

	mux.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			requireAuth(s, handleListNotes(s))(w, r)
		case http.MethodPost:
			requireAuth(s, handleCreateNote(s))(w, r)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})

	// Unknown routes → 404
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// The default pattern "/" in Go's ServeMux matches everything not
		// matched by a more specific pattern. Known routes are registered
		// above, so anything reaching here is truly unknown.
		writeError(w, http.StatusNotFound, "not found")
	})

	return mux
}

// ---------------------------------------------------------------------------
// Main
// ---------------------------------------------------------------------------

func main() {
	port := os.Getenv("PORT")
	if port == "" || port == "0" {
		port = "0"
	}

	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen error: %v\n", err)
		os.Exit(1)
	}

	addr := ln.Addr().String()
	fmt.Printf("LISTENING %s\n", addr)

	s := newStore()
	srv := &http.Server{Handler: buildMux(s)}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "serve error: %v\n", err)
		os.Exit(1)
	}
}
