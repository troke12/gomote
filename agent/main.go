// Package main — GoMote agent.
//
// Satu binary per machine. Menjalankan HTTP server yang mengekspos session
// Claude Code (tiap session = satu PTY) ke Android app lewat tailnet.
package main

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/user"

	"github.com/gorilla/websocket"
)

const (
	defaultPort  = 8090
	protocolVer  = "0.1"
	maxFrameSize = 64 * 1024
)

type Config struct {
	Port        int    `json:"port"`
	BearerToken string `json:"bearer_token"` // 32 byte acak, hex/base64
	ClaudeBin   string `json:"claude_bin"` // default: "claude" di PATH
	DeviceName  string `json:"device_name"`
}

var (
	manager *SessionManager
	upgrader = websocket.Upgrader{
		// Origin check bisa dikencangin nanti; auth utama = bearer token.
		CheckOrigin: func(r *http.Request) bool { return true },
	}
)

func main() {
	usr, _ := user.Current()
	cfg := Config{
		Port:        defaultPort,
		BearerToken: os.Getenv("GOMOTE_TOKEN"), // TODO: baca dari ~/.config/gomote/config.json
		ClaudeBin:   "claude",
		DeviceName:  hostname(),
	}
	_ = usr

	manager = NewSessionManager(ClaudeOptions{Binary: cfg.ClaudeBin})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/info", handleInfo)
	mux.HandleFunc("GET /api/sessions", handleListSessions)
	mux.HandleFunc("POST /api/sessions", handleCreateSession)
	mux.HandleFunc("DELETE /api/sessions/{id}", handleDeleteSession)
	mux.HandleFunc("GET /ws/sessions/{id}", handleWebSocket)

	// Auth middleware: bearer token wajib di semua endpoint.
	authed := requireBearer(cfg.BearerToken, mux)

	addr := fmt.Sprintf("0.0.0.0:%d", cfg.Port)
	log.Printf("gomote agent %s listening on %s (device=%s)", protocolVer, addr, cfg.DeviceName)
	if err := http.ListenAndServe(addr, authed); err != nil {
		log.Fatal(err)
	}
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}

// requireBearer memvalidasi header Authorization: Bearer <token>.
func requireBearer(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Authorization")
		want := "Bearer " + token
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// GET /api/info — identitas device, dipakai app buat discovery.
func handleInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"device_name": hostname(),
		"version":     protocolVer,
		"agent":       "gomote",
	})
}

// GET /api/sessions — daftar session aktif.
func handleListSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, manager.List())
}

// POST /api/sessions — spawn session Claude Code baru {cwd, profile}.
func handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Cwd     string `json:"cwd"`
		Profile string `json:"profile"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	sess, err := manager.Spawn(req.Cwd, req.Profile)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, sess)
}

// DELETE /api/sessions/{id}
func handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := manager.Kill(id); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /ws/sessions/{id} — upgrade ke WebSocket, lalu bridge
// output PTY → client dan client → PTY.
func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	id := r.PathValue("id")
	// TODO: hubungkan conn ke stream output session id, dan tulis
	// frame input ke PTY session tersebut.
	//   - output: manager.Subscribe(id) → io.Reader → conn.WriteMessage
	//   - input:  conn.ReadMessage → manager.Write(id, msg)
	_ = id
	<-manager.Done()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
