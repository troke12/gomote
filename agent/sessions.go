package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"sync"
)

// Session — one running Claude Code process inside a PTY.
type Session struct {
	ID      string `json:"id"`
	Cwd     string `json:"cwd"`
	Profile string `json:"profile"` // claude profile / account identity
	Status  string `json:"status"`  // running | exited

	proc   *os.Process // filled by T2 (real PTY spawn)
	subs   []chan []byte
	cancel func()
}

// SessionManager owns every session on this machine.
type SessionManager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	order    []string
	claudeBin string
	done     chan struct{}
}

func NewSessionManager(claudeBin string) *SessionManager {
	return &SessionManager{
		sessions:  map[string]*Session{},
		claudeBin: claudeBin,
		done:      make(chan struct{}),
	}
}

// Spawn registers a new session. T2 replaces this stub with a real
// pty.Start of the claude binary.
func (m *SessionManager) Spawn(cwd, profile string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := &Session{
		ID:      newID(),
		Cwd:     cwd,
		Profile: profile,
		Status:  "running",
	}
	m.sessions[s.ID] = s
	m.order = append(m.order, s.ID)
	return s, nil
}

func (m *SessionManager) List() []*Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Session, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.sessions[id])
	}
	return out
}

func (m *SessionManager) Kill(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return errNoSession
	}
	if s.cancel != nil {
		s.cancel()
	}
	delete(m.sessions, id)
	return nil
}

// Subscribe registers a WebSocket client on the session's output stream.
func (m *SessionManager) Subscribe(id string) (chan []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, errNoSession
	}
	ch := make(chan []byte, 64)
	s.subs = append(s.subs, ch)
	return ch, nil
}

func (m *SessionManager) Done() <-chan struct{} { return m.done }

var errNoSession = errNotFound{}

type errNotFound struct{}

func (errNotFound) Error() string { return "session not found" }

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var _ = os.Stdout
