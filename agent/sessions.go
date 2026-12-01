package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"sync"
)

// ClaudeOptions — opsi spawn binary claude.
type ClaudeOptions struct {
	Binary       string // path / nama binary "claude"
	Args         []string
	Env          []string // PATH, ANTHROPIC_API_KEY, dst.
	DefaultCwd   string
}

// Session — satu proses Claude Code yang jalan dalam PTY.
type Session struct {
	ID      string `json:"id"`
	Cwd     string `json:"cwd"`
	Profile string `json:"profile"` // nama profile claude (identitas account)
	Status  string `json:"status"`  // running | exited

	pty    *os.File
	subs   []chan []byte // subscriber output (fase 1)
	cancel func()
}

// SessionManager — registry & lifecycle semua session di machine ini.
type SessionManager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	order    []string
	opts     ClaudeOptions
	done     chan struct{}
}

func NewSessionManager(opts ClaudeOptions) *SessionManager {
	return &SessionManager{
		sessions: map[string]*Session{},
		opts:     opts,
		done:     make(chan struct{}),
	}
}

// Spawn memulai proses `claude` dalam PTY baru dan mendaftarnya.
// TODO (fase 1): pty.Start(exec.Command(...)), goroutine copy
// output PTY → subscriber channels.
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

// List mengembalikan session aktif.
func (m *SessionManager) List() []*Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Session, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.sessions[id])
	}
	return out
}

// Kill menghentikan session & melepas resource.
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

// Subscribe mendaftarkan WebSocket client ke stream output session.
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

// Done — channel global (agent shutdown).
func (m *SessionManager) Done() <-chan struct{} { return m.done }

var errNoSession = errNoSessionValue{}

type errNoSessionValue struct{}

func (errNoSessionValue) Error() string { return "session not found" }

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var _ = os.Stdout // pastikan import os terpakai
