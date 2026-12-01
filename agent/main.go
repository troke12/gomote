// GoMote agent — HTTP/WebSocket server exposing local Claude Code
// sessions to the Android app over the tailnet.
package main

import (
	"crypto/subtle"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const version = "0.2.0"

var (
	manager   *SessionManager
	tickets   = newTicketStore()
	authToken string
)

func main() {
	cfg := loadConfig()
	authToken = cfg.BearerToken

	manager = NewSessionManager(cfg.ClaudeBin)
	manager.SetSkipPermissions(cfg.SkipPermissions == nil || *cfg.SkipPermissions)

	advertise(cfg.Port, cfg.DeviceName) // mDNS broadcast for auto-discovery

	api := http.NewServeMux()
	api.HandleFunc("GET /api/info", handleInfo)
	api.HandleFunc("GET /api/sessions", handleListSessions)
	api.HandleFunc("POST /api/sessions", handleCreateSession)
	api.HandleFunc("POST /api/sessions/resume", handleResumeSession)
	api.HandleFunc("DELETE /api/sessions/{id}", handleDeleteSession)
	api.HandleFunc("GET /api/projects", handleProjects)
	api.HandleFunc("GET /api/projects/sessions", handleProjectSessions)
	api.HandleFunc("POST /api/ws-ticket", handleWsTicket)

	root := http.NewServeMux()
	// WebSocket does its own auth: bearer header OR single-use ticket.
	root.HandleFunc("GET /ws/sessions/{id}", handleWebSocket)
	root.Handle("/", bearerAuth(api))

	bind := cfg.Bind
	if bind == "" {
		bind = defaultBind()
	}
	if bind == "0.0.0.0" || bind == "::" {
		log.Printf("warning: binding to %s exposes the agent on every interface (token-only protection); prefer the tailnet IP", bind)
	}
	addr := net.JoinHostPort(bind, strconv.Itoa(cfg.Port))

	srv := &http.Server{
		Addr:              addr,
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("gomote agent v%s listening on %s (device=%s)", version, addr, cfg.DeviceName)
	log.Fatal(srv.ListenAndServe())
}

// bearerOK reports whether the request carries the correct bearer token.
func bearerOK(r *http.Request) bool {
	got := r.Header.Get("Authorization")
	want := "Bearer " + authToken
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// bearerAuth rejects requests without a matching bearer token.
func bearerAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !bearerOK(r) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// POST /api/ws-ticket — short-lived single-use ticket for WebView WS.
func handleWsTicket(w http.ResponseWriter, r *http.Request) {
	tk, ttl := tickets.issue()
	writeJSON(w, map[string]any{
		"ticket":             tk,
		"expires_in_seconds": int(ttl.Seconds()),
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

// POST /api/sessions — spawn a new Claude Code session {cwd, profile}.
func handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Cwd     string `json:"cwd"`
		Profile string `json:"profile"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Cwd == "~" || strings.HasPrefix(req.Cwd, "~/") {
		home, _ := os.UserHomeDir()
		req.Cwd = home + strings.TrimPrefix(req.Cwd, "~")
	}
	sess, err := manager.Spawn(req.Cwd, req.Profile)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, sess)
}

// GET /api/projects — folders that already contain Claude sessions.
func handleProjects(w http.ResponseWriter, r *http.Request) {
	list := groupProjects(scanClaudeSessions())
	if list == nil {
		list = []Project{}
	}
	writeJSON(w, list)
}

// GET /api/projects/sessions?path=<folder> — sessions in one project.
func handleProjectSessions(w http.ResponseWriter, r *http.Request) {
	project := r.URL.Query().Get("path")
	all := scanClaudeSessions()
	out := make([]sessionView, 0, len(all))
	for _, s := range all {
		if project != "" && s.Project != project {
			continue
		}
		out = append(out, sessionView{
			ClaudeSession: s,
			Running:       manager.Attach(s.ID) != nil,
		})
	}
	writeJSON(w, out)
}

// sessionView adds live-PTY state to a session discovered on disk.
type sessionView struct {
	ClaudeSession
	Running bool `json:"running"`
}

// POST /api/sessions/resume — open an existing Claude session in a PTY.
// Reuses the live PTY when one is already attached.
func handleResumeSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClaudeID string `json:"claude_id"`
		Cwd      string `json:"cwd"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ClaudeID == "" {
		http.Error(w, "claude_id is required", http.StatusBadRequest)
		return
	}
	if live := manager.Attach(req.ClaudeID); live != nil {
		writeJSON(w, live)
		return
	}
	sess, err := manager.SpawnResume(req.Cwd, req.ClaudeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, sess)
}

// DELETE /api/sessions/{id}
func handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	if err := manager.Kill(r.PathValue("id")); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
