// GoMote agent — HTTP/WebSocket server exposing local Claude Code
// sessions to the Android app over the tailnet.
//
// T1: HTTP server + bearer-auth middleware + /api/info.
package main

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"
)

const version = "0.1.0"

type Config struct {
	Port        int    `json:"port"`
	BearerToken string `json:"bearer_token"`
	DeviceName  string `json:"device_name"`
	ClaudeBin   string `json:"claude_bin"`
}

var (
	manager  *SessionManager
	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
)

func loadConfig() Config {
	c := Config{Port: 8090, ClaudeBin: "claude"}
	c.DeviceName, _ = os.Hostname()
	c.BearerToken = os.Getenv("GOMOTE_TOKEN")
	if c.BearerToken == "" {
		log.Fatal("GOMOTE_TOKEN env var is required")
	}
	return c
}

func main() {
	cfg := loadConfig()
	manager = NewSessionManager(cfg.ClaudeBin)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/info", handleInfo)
	mux.HandleFunc("GET /api/sessions", handleListSessions)
	mux.HandleFunc("POST /api/sessions", handleCreateSession)
	mux.HandleFunc("DELETE /api/sessions/{id}", handleDeleteSession)
	mux.HandleFunc("GET /ws/sessions/{id}", handleWebSocket)

	handler := bearerAuth(cfg.BearerToken, mux)

	addr := fmt.Sprintf("0.0.0.0:%d", cfg.Port)
	srv := &http.Server{Addr: addr, Handler: handler}
	log.Printf("gomote agent v%s listening on %s (device=%s)", version, addr, cfg.DeviceName)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

// bearerAuth rejects requests without a matching bearer token.
// Comparison is constant-time.
func bearerAuth(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("Authorization")
		want := "Bearer " + token
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type infoResponse struct {
	DeviceName string `json:"device_name"`
	Hostname   string `json:"hostname"`
	Version    string `json:"version"`
	ServerTime string `json:"server_time"`
}

// handleInfo — device identity, used by the app to register the device.
func handleInfo(w http.ResponseWriter, r *http.Request) {
	hostname, _ := os.Hostname()
	writeJSON(w, infoResponse{
		DeviceName: hostname,
		Hostname:   hostname,
		Version:    version,
		ServerTime: time.Now().UTC().Format(time.RFC3339),
	})
}

func handleListSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, manager.List())
}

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

func handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	if err := manager.Kill(r.PathValue("id")); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleWebSocket — minimal upgrade stub; full fan-out lands in T3.
func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	// Keep the connection open until the client disconnects.
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
