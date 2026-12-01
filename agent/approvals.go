package main

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ApprovalGuard: never inject Enter unless the permission prompt is still
// on screen. A wrong Enter can run a command or send a half-typed line.
var (
	errStaleEvent      = errorString("approval expired or unknown")
	errStalePrompt     = errorString("the prompt is no longer on screen")
	errAlreadyAnswered = errorString("event already resolved")
)

// ansiEscape strips CSI sequences so prompt patterns match the TUI.
var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")

var promptPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)do you want to proceed\?`),
	regexp.MustCompile(`(?i)\b1\.\s*yes\b`),
	regexp.MustCompile(`(?i)allow\b.{0,80}\bto (run|use|edit|create|delete|fetch)\b`),
	regexp.MustCompile(`(?i)press enter to confirm`),
	regexp.MustCompile(`(?i)waiting for your (input|response)`),
	regexp.MustCompile(`❯\s*\d`),
}

// promptOnScreen reports whether the tail of the scrollback still looks like
// a confirmation prompt.
func promptOnScreen(tail []byte) bool {
	plain := ansiEscape.ReplaceAll(tail, nil)
	for _, re := range promptPatterns {
		if re.Match(plain) {
			return true
		}
	}
	return false
}

// Approve answers a permission event. allow writes Enter (the default
// option), deny writes Esc. Every precondition must hold, otherwise the
// caller gets an error and the app opens the terminal instead.
func (m *SessionManager) Approve(ptyID, eventID string, allow bool, hub *EventHub) error {
	ev, ok := hub.Get(eventID)
	if !ok || ev.Kind != evPermission || ev.PtyID != ptyID {
		return errStaleEvent
	}
	if ev.ExpiresAt != nil && time.Now().After(*ev.ExpiresAt) {
		return errStaleEvent
	}
	if time.Since(ev.CreatedAt) > approvalTTL {
		return errStaleEvent
	}

	tail := m.Tail(ptyID, 8<<10)
	if len(tail) == 0 || !promptOnScreen(tail) {
		return errStalePrompt
	}
	if !hub.Resolve(eventID) {
		return errAlreadyAnswered
	}

	key := []byte("\r")
	if !allow {
		key = []byte("\x1b")
	}
	if err := m.Write(ptyID, key); err != nil {
		return err
	}

	hub.Publish(Event{
		Kind:     evResolved,
		Ref:      eventID,
		PtyID:    ptyID,
		ClaudeID: ev.ClaudeID,
		Cwd:      ev.Cwd,
		Title:    ev.Title,
		Body:     "Answered from the phone",
	})
	return nil
}

// Answer writes raw text to a session, optionally submitting it.
func (m *SessionManager) Answer(ptyID, text string, submit bool) error {
	if len(text) > 4096 {
		text = text[:4096]
	}
	payload := []byte(text)
	if submit {
		payload = append(payload, '\r')
	}
	return m.Write(ptyID, payload)
}

// POST /api/sessions/{id}/approve {event_id, decision}
func handleApprove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventID  string `json:"event_id"`
		Decision string `json:"decision"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.EventID == "" {
		http.Error(w, "event_id is required", http.StatusBadRequest)
		return
	}
	decision := strings.ToLower(req.Decision)
	if decision != "allow" && decision != "deny" {
		http.Error(w, `decision must be "allow" or "deny"`, http.StatusBadRequest)
		return
	}

	err := manager.Approve(r.PathValue("id"), req.EventID, decision == "allow", eventHub)
	switch err {
	case nil:
		writeJSON(w, map[string]any{"resolved": true})
	case errNoSession, errNotFound{}:
		http.Error(w, err.Error(), http.StatusNotFound)
	default:
		http.Error(w, err.Error(), http.StatusConflict)
	}
}

// POST /api/sessions/{id}/input {text, submit, event_id?}
func handleInput(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text    string `json:"text"`
		Submit  bool   `json:"submit"`
		EventID string `json:"event_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ptyID := r.PathValue("id")
	if err := manager.Answer(ptyID, req.Text, req.Submit); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	if req.EventID != "" && eventHub.Resolve(req.EventID) {
		if ev, ok := eventHub.Get(req.EventID); ok {
			eventHub.Publish(Event{
				Kind:     evResolved,
				Ref:      req.EventID,
				PtyID:    ptyID,
				ClaudeID: ev.ClaudeID,
				Cwd:      ev.Cwd,
				Title:    ev.Title,
				Body:     "Replied from the phone",
			})
		}
	}
	writeJSON(w, map[string]any{"ok": true})
}
