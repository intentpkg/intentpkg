package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
)

// User represents a registered user
type User struct {
	Username string
	Password string
	Counter  int
}

// App holds the application state
type App struct {
	mu    sync.Mutex
	users map[string]*User
	// Map token -> username for quick lookup
	tokens map[string]string
}

func NewApp() *App {
	return &App{
		users:  make(map[string]*User),
		tokens: make(map[string]string),
	}
}

// Health handler
func (app *App) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// Register handler
func (app *App) register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "", http.StatusNotFound)
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	body, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(body, &req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid request"})
		return
	}

	if req.Username == "" || req.Password == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "username and password are required"})
		return
	}

	app.mu.Lock()
	defer app.mu.Unlock()

	if _, exists := app.users[req.Username]; exists {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{"error": "user already exists"})
		return
	}

	app.users[req.Username] = &User{
		Username: req.Username,
		Password: req.Password,
		Counter:  0,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"username": req.Username})
}

// Login handler
func (app *App) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "", http.StatusNotFound)
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	body, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(body, &req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid request"})
		return
	}

	if req.Username == "" || req.Password == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "username and password are required"})
		return
	}

	app.mu.Lock()
	user, exists := app.users[req.Username]
	app.mu.Unlock()

	if !exists || user.Password != req.Password {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "invalid credentials"})
		return
	}

	// Generate a token (simple approach: username:timestamp)
	token := fmt.Sprintf("%s:%d", req.Username, os.Getpid())

	app.mu.Lock()
	app.tokens[token] = req.Username
	app.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"token": token})
}

// requireAuth middleware
func (app *App) requireAuth(w http.ResponseWriter, r *http.Request) (string, bool) {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return "", false
	}

	token := strings.TrimPrefix(auth, "Bearer ")
	app.mu.Lock()
	username, ok := app.tokens[token]
	app.mu.Unlock()

	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return "", false
	}

	return username, true
}

// GetCounter handler
func (app *App) getCounter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "", http.StatusNotFound)
		return
	}

	username, ok := app.requireAuth(w, r)
	if !ok {
		return
	}

	app.mu.Lock()
	user, _ := app.users[username]
	value := user.Counter
	app.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]int{"value": value})
}

// IncrementCounter handler
func (app *App) incrementCounter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "", http.StatusNotFound)
		return
	}

	username, ok := app.requireAuth(w, r)
	if !ok {
		return
	}

	var req struct {
		By *int `json:"by"`
	}

	body, _ := io.ReadAll(r.Body)
	if len(body) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid request"})
			return
		}
	}

	by := 1
	if req.By != nil {
		by = *req.By
	}

	if by <= 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		json.NewEncoder(w).Encode(map[string]string{"error": "by must be positive"})
		return
	}

	app.mu.Lock()
	user := app.users[username]
	user.Counter += by
	newValue := user.Counter
	app.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]int{"value": newValue})
}

// NotFoundHandler handles 404s
func (app *App) notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	json.NewEncoder(w).Encode(map[string]string{"error": "not found"})
}

func main() {
	app := NewApp()

	// Register handlers
	http.HandleFunc("/health", app.health)
	http.HandleFunc("/register", app.register)
	http.HandleFunc("/login", app.login)
	http.HandleFunc("/counter", app.getCounter)
	http.HandleFunc("/counter/increment", app.incrementCounter)
	http.HandleFunc("/", app.notFound)

	// Determine port
	port := os.Getenv("PORT")
	if port == "" || port == "0" {
		port = "0"
	}

	// Bind listener
	listener, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to bind: %v\n", err)
		os.Exit(1)
	}

	// Print LISTENING line
	fmt.Printf("LISTENING %s\n", listener.Addr().String())

	// Serve
	if err := http.Serve(listener, nil); err != nil {
		fmt.Fprintf(os.Stderr, "serve failed: %v\n", err)
		os.Exit(1)
	}
}
