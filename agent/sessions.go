package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/creack/pty"
)

// idleAfter — how long a session must stay silent before the agent
// sends a GOMOTE_IDLE frame (T11 push-notification trigger).
const idleAfter = 2 * time.Second

// Session — one running Claude Code process inside a PTY.
type Session struct {
	ID      string `json:"id"`
	Cwd     string `json:"cwd"`
	Profile string `json:"profile"` // claude profile / account identity
	Status  string `json:"status"`  // running | exited
	Pid     int    `json:"pid"`

	pty    *os.File
	subs   []chan []byte
	cancel func()

	idleTimer *time.Timer
}

// SessionManager owns every session on this machine.
type SessionManager struct {
	mu        sync.RWMutex
	sessions  map[string]*Session
	order     []string
	claudeBin string
	done      chan struct{}
}

func NewSessionManager(claudeBin string) *SessionManager {
	return &SessionManager{
		sessions:  map[string]*Session{},
		claudeBin: claudeBin,
		done:      make(chan struct{}),
	}
}

// Spawn starts `claude` inside a fresh PTY and registers the session.
// A goroutine pumps PTY output to all subscribers (fan-out).
func (m *SessionManager) Spawn(cwd, profile string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if cwd == "" {
		cwd, _ = os.UserHomeDir()
	}
	cmd := exec.Command(m.claudeBin)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "GOMOTE_PROFILE="+profile)

	pt, err := pty.Start(cmd)
	if err != nil {
		return nil, err
	}

	s := &Session{
		ID:      newID(),
		Cwd:     cwd,
		Profile: profile,
		Status:  "running",
		Pid:     cmd.Process.Pid,
		pty:     pt,
	}
	s.idleTimer = time.AfterFunc(idleAfter, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, ch := range s.subs {
			select {
			case ch <- []byte("GOMOTE_IDLE"):
			default:
			}
		}
	})
	s.cancel = func() { _ = pt.Close() }
	m.sessions[s.ID] = s
	m.order = append(m.order, s.ID)
	m.persist()

	// Output pump: PTY → subscriber channels.
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := s.pty.Read(buf)
			if n > 0 {
				m.broadcast(s.ID, buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()

	// Exit watcher: flip status when the process ends.
	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		if cur, ok := m.sessions[s.ID]; ok {
			cur.Status = "exited"
		}
		m.persist()
		m.mu.Unlock()
	}()

	return s, nil
}

// broadcast copies output bytes to every subscriber of the session.
// Slow subscribers drop frames rather than blocking the PTY reader.
func (m *SessionManager) broadcast(id string, data []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return
	}
	for _, ch := range s.subs {
		select {
		case ch <- data:
		default:
		}
	}
	if s.idleTimer != nil {
		s.idleTimer.Reset(idleAfter)
	}
}

// Write injects input into the session's PTY.
func (m *SessionManager) Write(id string, data []byte) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[id]
	if !ok {
		return errNoSession
	}
	if s.pty == nil {
		return errNotAttached // restored session whose PTY was lost
	}
	_, err := s.pty.Write(data)
	return err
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
	// Drop the id from `order` too, so List() never returns stale entries.
	newOrder := make([]string, 0, len(m.order))
	for _, o := range m.order {
		if o != id {
			newOrder = append(newOrder, o)
		}
	}
	m.order = newOrder
	m.persist()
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

// errNotAttached — session exists but its PTY was lost (e.g. after an
// agent restart that didn't persist the master fd).
var errNotAttached = errorString("session not attached to a PTY")

type errorString string

func (e errorString) Error() string { return string(e) }

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
