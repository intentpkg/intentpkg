package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// User represents a registered user
type User struct {
	Username string
	Password string
}

// Note represents a user's note
type Note struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Server holds all in-memory state
type Server struct {
	mu       sync.RWMutex
	users    map[string]*User   // username -> user
	tokens   map[string]string  // token -> username
	notes    map[string][]*Note // username -> notes
	noteSeq  int                // counter for note IDs
	tokenSeq int                // counter for token generation
}

// NewServer creates a new server with initialized state
func NewServer() *Server {
	return &Server{
		users:  make(map[string]*User),
		tokens: make(map[string]string),
		notes:  make(map[string][]*Note),
	}
}

// generateToken creates a unique bearer token
func (s *Server) generateToken() string {
	s.tokenSeq++
	return fmt.Sprintf("token_%d", s.tokenSeq)
}

// generateNoteID creates a unique note ID
func (s *Server) generateNoteID() string {
	s.noteSeq++
	return fmt.Sprintf("note_%d", s.noteSeq)
}

// getUserFromToken extracts username from a valid bearer token
func (s *Server) getUserFromToken(token string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tokens[token]
}

// authMiddleware checks for a valid bearer token on protected routes
func (s *Server) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			respondError(w, 401, "unauthorized")
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			respondError(w, 401, "unauthorized")
			return
		}

		token := parts[1]
		username := s.getUserFromToken(token)
		if username == "" {
			respondError(w, 401, "unauthorized")
			return
		}

		// Store username in context for handler use
		r.Header.Set("X-Username", username)
		next(w, r)
	}
}

// Health handler - GET /health
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// Register handler - POST /register
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "", http.StatusNotFound)
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, 400, "invalid request")
		return
	}

	// Check for missing or empty fields
	if req.Username == "" || req.Password == "" {
		respondError(w, 400, "invalid request")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Check if user already exists
	if _, exists := s.users[req.Username]; exists {
		respondError(w, 409, "duplicate")
		return
	}

	// Create user
	s.users[req.Username] = &User{
		Username: req.Username,
		Password: req.Password,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"username": req.Username})
}

// Login handler - POST /login
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "", http.StatusNotFound)
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, 400, "invalid request")
		return
	}

	// Check for missing or empty fields
	if req.Username == "" || req.Password == "" {
		respondError(w, 400, "invalid request")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Validate credentials
	user, exists := s.users[req.Username]
	if !exists || user.Password != req.Password {
		respondError(w, 401, "unauthorized")
		return
	}

	// Generate token
	token := s.generateToken()
	s.tokens[token] = req.Username

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"token": token})
}

// GetNotes handler - GET /notes
func (s *Server) handleGetNotes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respondError(w, 404, "not found")
		return
	}

	username := r.Header.Get("X-Username")

	s.mu.RLock()
	defer s.mu.RUnlock()

	notes := s.notes[username]
	if notes == nil {
		notes = []*Note{}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(notes)
}

// CreateNote handler - POST /notes
func (s *Server) handleCreateNote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondError(w, 404, "not found")
		return
	}

	var req struct {
		Text string `json:"text"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, 422, "unprocessable")
		return
	}

	// Check for empty/missing text
	if req.Text == "" {
		respondError(w, 422, "unprocessable")
		return
	}

	username := r.Header.Get("X-Username")

	s.mu.Lock()
	defer s.mu.Unlock()

	// Generate note ID and create note
	noteID := s.generateNoteID()
	note := &Note{
		ID:   noteID,
		Text: req.Text,
	}

	s.notes[username] = append(s.notes[username], note)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(note)
}

// respondError sends a JSON error response
func respondError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// findFreePort finds an available port on localhost
func findFreePort() (int, error) {
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{
		IP:   net.ParseIP("127.0.0.1"),
		Port: 0,
	})
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

func main() {
	server := NewServer()

	// Determine port
	portStr := os.Getenv("PORT")
	var port int
	var err error

	if portStr == "" || portStr == "0" {
		port, err = findFreePort()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to find free port: %v\n", err)
			os.Exit(1)
		}
	} else {
		_, err := fmt.Sscanf(portStr, "%d", &port)
		if err != nil || port <= 0 {
			fmt.Fprintf(os.Stderr, "Invalid PORT: %s\n", portStr)
			os.Exit(1)
		}
	}

	addr := fmt.Sprintf("127.0.0.1:%d", port)

	// Register routes
	mux := http.NewServeMux()

	mux.HandleFunc("/health", server.handleHealth)
	mux.HandleFunc("/register", server.handleRegister)
	mux.HandleFunc("/login", server.handleLogin)

	// Handle /notes with both GET and POST, with auth middleware
	mux.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			server.authMiddleware(server.handleGetNotes)(w, r)
		} else if r.Method == http.MethodPost {
			server.authMiddleware(server.handleCreateNote)(w, r)
		} else {
			http.Error(w, "", http.StatusNotFound)
		}
	})

	// Catch-all for unknown routes
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.Error(w, "", http.StatusNotFound)
			return
		}
		http.Error(w, "", http.StatusNotFound)
	})

	// Print startup message to stdout before starting server
	fmt.Printf("LISTENING %s\n", addr)
	os.Stdout.Sync()

	// Create HTTP server with timeout for health endpoint
	httpServer := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 5 * time.Second,
	}

	// Start server
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}
}
