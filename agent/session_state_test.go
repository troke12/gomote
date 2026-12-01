package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stateOf returns the derived state of a live PTY.
func stateOf(t *testing.T, m *SessionManager, id string) SessionState {
	t.Helper()
	for _, v := range m.Views() {
		if v.ID == id {
			return v.SessionState
		}
	}
	t.Fatalf("session %s not found", id)
	return SessionState{}
}

func TestLiveStateStartsRunning(t *testing.T) {
	m := newTestManager(t)
	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)

	st := stateOf(t, m, s.ID)
	if st.State != stateRunning {
		t.Fatalf("state = %q, want running", st.State)
	}
	if st.LastOutputAt == nil {
		t.Fatal("last_output_at must be set")
	}
}

func TestMarkEventNeedsInputAndFinished(t *testing.T) {
	m := newTestManager(t)
	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)

	m.MarkEvent(s.ID, evPermission, "Claude needs your permission", time.Now())
	st := stateOf(t, m, s.ID)
	if st.State != stateNeedsInput {
		t.Fatalf("state = %q, want needs_input", st.State)
	}
	if st.WaitingSince == nil {
		t.Fatal("waiting_since must be set")
	}
	if st.LastEvent != evPermission || st.LastBody == "" {
		t.Fatalf("last event = %q %q", st.LastEvent, st.LastBody)
	}

	m.MarkEvent(s.ID, evFinished, "Claude finished", time.Now())
	st = stateOf(t, m, s.ID)
	if st.State != stateIdle {
		t.Fatalf("state = %q, want idle", st.State)
	}
	if st.WaitingSince != nil {
		t.Fatal("waiting_since must be cleared after finished")
	}
}

func TestWriteClearsWaiting(t *testing.T) {
	oldHub := eventHub
	eventHub = newEventHub("dev")
	defer func() { eventHub = oldHub }()

	m := newTestManager(t)
	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)

	m.MarkEvent(s.ID, evQuestion, "Which database?", time.Now())
	if stateOf(t, m, s.ID).State != stateNeedsInput {
		t.Fatal("expected needs_input")
	}
	if err := m.Write(s.ID, []byte("answer\r")); err != nil {
		t.Fatalf("write: %v", err)
	}
	st := stateOf(t, m, s.ID)
	if st.State != stateRunning {
		t.Fatalf("state = %q, want running after input", st.State)
	}
	if st.WaitingSince != nil {
		t.Fatal("waiting_since must be cleared after input")
	}

	foundState := false
	for _, ev := range eventHub.Since(0, 0) {
		if ev.Kind == evState && ev.PtyID == s.ID && ev.Body == stateRunning {
			foundState = true
		}
	}
	if !foundState {
		t.Fatal("expected a state event after write cleared waiting")
	}
}

func TestInboxOrdersNeedsInputFirst(t *testing.T) {
	m := newTestManager(t)
	a, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(a.ID)
	b, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(b.ID)

	m.MarkEvent(b.ID, evPermission, "needs you", time.Now())

	items := m.Inbox()
	if len(items) != 2 {
		t.Fatalf("inbox has %d items", len(items))
	}
	if items[0].PtyID != b.ID {
		t.Fatalf("first item = %s, want the needs_input session %s", items[0].PtyID, b.ID)
	}
	if items[0].State != stateNeedsInput {
		t.Fatalf("state = %q", items[0].State)
	}
	if items[0].Title == "" {
		t.Fatal("title must be set")
	}
}

func TestExitedSessionState(t *testing.T) {
	m := newTestManager(t)
	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	if err := m.Kill(s.ID); err != nil {
		t.Fatalf("kill: %v", err)
	}
	// Kill removes the session; an exited PTY keeps its entry instead.
	m2 := newTestManager(t)
	s2, err := m2.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	m2.mu.Lock()
	m2.sessions[s2.ID].Status = "exited"
	m2.mu.Unlock()
	if got := stateOf(t, m2, s2.ID).State; got != stateExited {
		t.Fatalf("state = %q, want exited", got)
	}
	_ = m2.Kill(s2.ID)
}

func TestSessionListIncludesState(t *testing.T) {
	oldManager := manager
	m := newTestManager(t)
	manager = m
	defer func() { manager = oldManager }()

	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)
	m.MarkEvent(s.ID, evQuestion, "pick one", time.Now())

	srv := httptest.NewServer(http.HandlerFunc(handleListSessions))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var views []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&views); err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 {
		t.Fatalf("got %d sessions", len(views))
	}
	if views[0]["state"] != stateNeedsInput {
		t.Fatalf("state = %v", views[0]["state"])
	}
	if _, ok := views[0]["waiting_since"]; !ok {
		t.Fatal("waiting_since missing")
	}
}

func TestInboxEndpoint(t *testing.T) {
	oldManager := manager
	m := newTestManager(t)
	manager = m
	defer func() { manager = oldManager }()

	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)
	m.MarkEvent(s.ID, evPermission, "approve?", time.Now())

	srv := httptest.NewServer(http.HandlerFunc(handleInbox))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var items []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("got %d items", len(items))
	}
	if items[0]["state"] != stateNeedsInput {
		t.Fatalf("state = %v", items[0]["state"])
	}
	if items[0]["pty_id"] != s.ID {
		t.Fatalf("pty_id = %v", items[0]["pty_id"])
	}
}

func TestProjectSessionsCarryState(t *testing.T) {
	oldManager := manager
	m := newTestManager(t)
	manager = m
	defer func() { manager = oldManager }()

	dir := t.TempDir()
	claudeDir := filepath.Join(dir, "claude", "projects", "p")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","cwd":"/tmp/proj","sessionId":"sess-1","message":{"content":"hello there"}}` + "\n"
	if err := os.WriteFile(filepath.Join(claudeDir, "sess-1.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOMOTE_CLAUDE_DIR", filepath.Join(dir, "claude"))

	srv := httptest.NewServer(http.HandlerFunc(handleProjectSessions))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var views []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&views); err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 {
		t.Fatalf("got %d sessions", len(views))
	}
	// A session on disk without a live PTY is idle, not running.
	if views[0]["state"] != stateIdle {
		t.Fatalf("state = %v", views[0]["state"])
	}
	if views[0]["running"] != false {
		t.Fatalf("running = %v", views[0]["running"])
	}
}

func TestHookMarksSessionNeedsInput(t *testing.T) {
	oldHub, oldManager := eventHub, manager
	m := newTestManager(t)
	eventHub, manager = newEventHub("dev"), m
	defer func() { eventHub, manager = oldHub, oldManager }()

	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)

	srv := httptest.NewServer(http.HandlerFunc(handleHook))
	defer srv.Close()

	body := `{"session_id":"sess-42","cwd":"/tmp/proj","message":"Claude needs your permission to use Bash"}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"?kind=notify", strings.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d", resp.StatusCode)
	}

	// The hook was not bound to the live PTY, so the state stays running.
	if got := stateOf(t, m, s.ID).State; got != stateRunning {
		t.Fatalf("state = %q for an unbound hook", got)
	}

	// Now bind it: mark the session with a Claude id and retry.
	m.mu.Lock()
	m.sessions[s.ID].ClaudeID = "sess-42"
	m.byClaude["sess-42"] = s.ID
	m.mu.Unlock()

	req, _ = http.NewRequest(http.MethodPost, srv.URL+"?kind=notify", strings.NewReader(body))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	st := stateOf(t, m, s.ID)
	if st.State != stateNeedsInput {
		t.Fatalf("state = %q, want needs_input", st.State)
	}
	if st.LastEvent != evPermission {
		t.Fatalf("last_event = %q", st.LastEvent)
	}
}
