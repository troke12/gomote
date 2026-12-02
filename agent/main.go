// GoMote agent — HTTP/WebSocket server exposing local Claude Code
// sessions to the Android app over the tailnet.
package main

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const version = "0.4.0"

var (
	manager   *SessionManager
	tickets   = newTicketStore()
	authToken string
	eventHub  *EventHub
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "hook":
			os.Exit(runHook(os.Args[2:]))
		case "pair":
			os.Exit(runPair(os.Args[2:]))
		case "install-hooks":
			os.Exit(runInstallHooks(os.Args[2:]))
		case "uninstall-hooks":
			os.Exit(runUninstallHooks(os.Args[2:]))
		case "version", "-version", "--version":
			fmt.Println(version)
			return
		default:
			fmt.Fprintf(os.Stderr,
				"usage: %s [hook notify|stop | pair | install-hooks | uninstall-hooks | version]\n",
				filepath.Base(os.Args[0]))
			os.Exit(2)
		}
	}
	runServer()
}

func runServer() {
	cfg := loadConfig()
	if err := cfg.validate(); err != nil {
		log.Fatal(err)
	}
	authToken = cfg.BearerToken
	eventHub = newEventHub(cfg.DeviceName)

	manager = NewSessionManager(cfg.ClaudeBin)
	manager.SetSkipPermissions(cfg.SkipPermissions == nil || *cfg.SkipPermissions)

	advertise(cfg.Port, cfg.DeviceName) // mDNS broadcast for auto-discovery

	api := http.NewServeMux()
	api.HandleFunc("GET /api/info", handleInfo)
	api.HandleFunc("GET /api/sessions", handleListSessions)
	api.HandleFunc("POST /api/sessions", handleCreateSession)
	api.HandleFunc("POST /api/sessions/resume", handleResumeSession)
	api.HandleFunc("DELETE /api/sessions/{id}", handleDeleteSession)
	api.HandleFunc("POST /api/sessions/{id}/approve", handleApprove)
	api.HandleFunc("POST /api/sessions/{id}/input", handleInput)
	api.HandleFunc("GET /api/projects", handleProjects)
	api.HandleFunc("GET /api/projects/sessions", handleProjectSessions)
	api.HandleFunc("POST /api/projects/sessions/alias", handleSessionAlias)
	api.HandleFunc("POST /api/projects/sessions/archive", handleArchiveSession)
	api.HandleFunc("GET /api/search", handleSearch)
	api.HandleFunc("GET /api/sessions/{id}/diff", handleSessionDiff)
	api.HandleFunc("POST /api/sessions/{id}/upload", handleSessionUpload)
	api.HandleFunc("GET /api/events", handleEvents)
	api.HandleFunc("GET /api/inbox", handleInbox)
	api.HandleFunc("POST /api/ws-ticket", handleWsTicket)

	bind := cfg.Bind
	if bind == "" {
		bind = defaultBind()
	}
	pairing = newPairStore()
	pairDevice = cfg.DeviceName
	pairPort = cfg.Port
	pairHostAddr = advertisedHost(bind)

	root := http.NewServeMux()
	// WebSockets do their own auth: bearer header OR single-use ticket.
	root.HandleFunc("GET /ws/sessions/{id}", handleWebSocket)
	root.HandleFunc("GET /ws/events", handleEventSocket)
	root.HandleFunc("GET /app", handleWebApp)
	root.HandleFunc("GET /app/", handleWebApp)
	// The only unauthenticated route: a single-use pairing code is the
	// credential. See handlePairRedeem.
	root.HandleFunc("POST /api/pair", handlePairRedeem)
	root.Handle("/", bearerAuth(api))

	startHookListener(cfg)

	if bind == "0.0.0.0" || bind == "::" {
		log.Printf("warning: binding to %s exposes the agent on every interface (token-only protection); prefer the tailnet IP", bind)
	}
	addr := net.JoinHostPort(bind, strconv.Itoa(cfg.Port))

	srv := &http.Server{
		Addr:              addr,
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("gomote agent v%s listening on %s (device=%s, hooks=127.0.0.1:%d)",
		version, addr, cfg.DeviceName, cfg.HookPort)
	log.Fatal(srv.ListenAndServe())
}

// startHookListener serves Claude hooks on loopback only, even when the main
// listener is bound to 0.0.0.0 for WSL.
func startHookListener(cfg Config) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /internal/hook", handleHook)
	mux.HandleFunc("POST /internal/pair", handlePairIssue)

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.HookPort))
	srv := &http.Server{
		Addr:              addr,
		Handler:           bearerAuth(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil {
			log.Printf("hook listener disabled (%s): %v", addr, err)
		}
	}()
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
	writeJSON(w, manager.Views())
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
		view := sessionView{
			ClaudeSession: s,
			SessionState:  SessionState{State: stateIdle},
		}
		if title := displayTitle(s); title != "" {
			view.Title = title
		}
		if live := manager.Attach(s.ID); live != nil {
			view.Running = true
			view.PtyID = live.ID
			view.SessionState = live.liveState()
		}
		out = append(out, view)
	}
	writeJSON(w, out)
}

// GET /api/inbox — live sessions of this device, most urgent first.
func handleInbox(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, manager.Inbox())
}

// sessionView adds live-PTY state to a session discovered on disk.
type sessionView struct {
	ClaudeSession
	Running bool   `json:"running"`
	PtyID   string `json:"pty_id,omitempty"`
	SessionState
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
