package main

import (
	"log"
	"time"
)

const (
	heuristicIdleAfter = 8 * time.Second
	hookSuppressWindow = 60 * time.Second
)

func (m *SessionManager) noteHookForSession(ptyID string, at time.Time) {
	if m == nil || ptyID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[ptyID]; ok {
		s.lastHookAt = at
	}
}

func (m *SessionManager) checkHeuristicWaiting(id string) {
	if m == nil || eventHub == nil {
		return
	}
	m.mu.Lock()
	s, ok := m.sessions[id]
	if !ok || s.Status == "exited" {
		m.mu.Unlock()
		return
	}
	if len(s.subs) == 0 {
		m.mu.Unlock()
		return // only for sessions with a live subscriber
	}
	if !s.lastHookAt.IsZero() && time.Since(s.lastHookAt) < hookSuppressWindow {
		m.mu.Unlock()
		return
	}
	if s.waiting() || s.lastEvent == evFinished || s.lastEvent == evWaiting {
		m.mu.Unlock()
		return
	}
	if time.Since(s.lastOutputAt) < heuristicIdleAfter {
		m.mu.Unlock()
		return
	}
	tail := append([]byte(nil), s.out...)
	if len(tail) > 8<<10 {
		tail = tail[len(tail)-8<<10:]
	}
	if !promptOnScreen(tail) {
		m.mu.Unlock()
		return
	}
	s.lastEvent = evWaiting
	s.lastBody = "Claude is waiting for input"
	s.waitingSince = time.Now()
	s.waitingKind = evWaiting
	snap := s.snapshot()
	m.mu.Unlock()

	eventHub.Publish(Event{
		Kind:     evWaiting,
		PtyID:    snap.ID,
		ClaudeID: snap.ClaudeID,
		Cwd:      snap.Cwd,
		Title:    projectTitle(snap.Cwd),
		Body:     "Claude is waiting for input",
	})
	m.publishState(snap)
	log.Printf("heuristic: waiting %s/%s", snap.ID, snap.ClaudeID)
}
