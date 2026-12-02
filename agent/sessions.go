package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

const (
	// idleAfter — how long a session must stay silent before the agent
	// sends a GOMOTE_IDLE frame (push-notification trigger).
	idleAfter = 2 * time.Second

	// scrollbackMax — bytes of recent output replayed to new subscribers.
	scrollbackMax = 256 * 1024

	// subBuffer — per-subscriber frame queue; slow clients drop frames.
	subBuffer = 256
)

// Session — one PTY running Claude Code (fresh or resumed).
type Session struct {
	ID       string `json:"id"`                  // pty id used by the app
	ClaudeID string `json:"claude_id,omitempty"` // Claude session id (resume key)
	Cwd      string `json:"cwd"`
	Profile  string `json:"profile"`
	Status   string `json:"status"` // running | exited
	Pid      int    `json:"pid"`

	pty       *os.File
	subs      []chan []byte
	out       []byte // scrollback ring (tail-trimmed)
	idleTimer *time.Timer
	linger    *time.Timer
	cancel    func()

	// Live state, derived from PTY output and hook events.
	lastOutputAt time.Time
	lastEvent    string
	lastBody     string
	waitingSince time.Time
	waitingKind  string
	lastHookAt   time.Time
}

// Session states shown in the app.
const (
	stateRunning    = "running"
	stateIdle       = "idle"
	stateNeedsInput = "needs_input"
	stateExited     = "exited"
)

// SessionState — the app-facing state of one session.
type SessionState struct {
	State        string     `json:"state"`
	LastOutputAt *time.Time `json:"last_output_at,omitempty"`
	LastEvent    string     `json:"last_event,omitempty"`
	LastBody     string     `json:"last_body,omitempty"`
	WaitingSince *time.Time `json:"waiting_since,omitempty"`
}

// waiting reports whether the session is blocked on the user. A
// permission prompt goes stale after the approval TTL: Claude may have
// continued on its own, and the phone must stop asking for an answer.
func (s *Session) waiting() bool {
	if s.waitingSince.IsZero() {
		return false
	}
	if s.waitingKind == evPermission && time.Since(s.waitingSince) > approvalTTL {
		return false
	}
	return true
}

// liveState derives the state shown in the app. A session is
// needs_input while a permission/question event is unanswered, idle after
// Claude finished, and running otherwise.
func (s *Session) liveState() SessionState {
	out := SessionState{LastEvent: s.lastEvent, LastBody: s.lastBody}
	if !s.lastOutputAt.IsZero() {
		t := s.lastOutputAt
		out.LastOutputAt = &t
	}
	switch {
	case s.Status == "exited":
		out.State = stateExited
	case s.waiting():
		out.State = stateNeedsInput
		t := s.waitingSince
		out.WaitingSince = &t
	case s.lastEvent == evFinished:
		out.State = stateIdle
	default:
		out.State = stateRunning
	}
	return out
}

// SessionManager owns every PTY on this machine.
type SessionManager struct {
	mu        sync.RWMutex
	sessions  map[string]*Session
	order     []string
	byClaude  map[string]string // claude session id → pty id
	claudeBin string
	skipPerms bool
	done      chan struct{}

	// ResumeArgs builds the CLI args used to resume a Claude session.
	ResumeArgs func(id string) []string
	// DetachGrace keeps a PTY alive briefly after the last viewer leaves.
	DetachGrace time.Duration
}

func NewSessionManager(claudeBin string) *SessionManager {
	return &SessionManager{
		sessions:    map[string]*Session{},
		byClaude:    map[string]string{},
		claudeBin:   claudeBin,
		done:        make(chan struct{}),
		ResumeArgs:  func(id string) []string { return []string{"--resume", id} },
		DetachGrace: 120 * time.Second,
	}
}

// SetSkipPermissions makes every launch use --dangerously-skip-permissions
// with IS_SANDBOX=1, so Claude Code never stops on a tool prompt. Only safe
// when the agent itself runs in a disposable sandbox (WSL/container).
func (m *SessionManager) SetSkipPermissions(on bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.skipPerms = on
}

// launchSpec prepends the permission flags and extra environment used to
// launch Claude. Callers must hold m.mu (or be in spawn).
func (m *SessionManager) launchSpec(args []string) ([]string, []string) {
	if !m.skipPerms {
		return args, nil
	}
	return append([]string{"--dangerously-skip-permissions"}, args...), []string{"IS_SANDBOX=1"}
}

// Spawn starts a fresh `claude` in cwd.
func (m *SessionManager) Spawn(cwd, profile string) (*Session, error) {
	return m.spawn(cwd, profile, nil, "")
}

// SpawnResume opens an existing Claude session with `claude --resume <id>`.
func (m *SessionManager) SpawnResume(cwd, claudeID string) (*Session, error) {
	if claudeID == "" {
		return nil, errBadClaudeID
	}
	return m.spawn(cwd, "", m.ResumeArgs(claudeID), claudeID)
}

// Attach returns the live PTY already bound to a Claude session, if any.
func (m *SessionManager) Attach(claudeID string) *Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ptyID, ok := m.byClaude[claudeID]
	if !ok {
		return nil
	}
	s, ok := m.sessions[ptyID]
	if !ok {
		return nil
	}
	return s
}

// Find returns a live PTY by its PTY id.
func (m *SessionManager) Find(id string) *Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sessions[id]
}

// spawn is the shared PTY launcher.
func (m *SessionManager) spawn(cwd, profile string, args []string, claudeID string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if cwd == "" {
		cwd, _ = os.UserHomeDir()
	}
	if fi, err := os.Stat(cwd); err != nil || !fi.IsDir() {
		return nil, errBadCwd
	}

	extraArgs, extraEnv := m.launchSpec(args)
	cmd := exec.Command(m.claudeBin, extraArgs...)
	cmd.Dir = cwd
	cmd.Env = append(append(os.Environ(), "GOMOTE_PROFILE="+profile), extraEnv...)

	pt, err := pty.Start(cmd) // makes the child a session leader (setsid)
	if err != nil {
		return nil, err
	}

	s := &Session{
		ID:           newID(),
		ClaudeID:     claudeID,
		Cwd:          cwd,
		Profile:      profile,
		Status:       "running",
		Pid:          cmd.Process.Pid,
		pty:          pt,
		lastOutputAt: time.Now(),
	}
	s.cancel = func() { _ = pt.Close() }
	s.idleTimer = time.AfterFunc(idleAfter, func() { m.pushIdle(s) })

	m.sessions[s.ID] = s
	m.order = append(m.order, s.ID)
	if claudeID != "" {
		m.byClaude[claudeID] = s.ID
	}

	// Output pump: PTY → scrollback + subscriber channels.
	go func() {
		buf := make([]byte, 8192)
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

	// Exit watcher: flip status and unbind the Claude id.
	go func() {
		_ = cmd.Wait()
		m.mu.Lock()
		_, stillTracked := m.sessions[s.ID]
		if cur, ok := m.sessions[s.ID]; ok {
			cur.Status = "exited"
		}
		if claudeID != "" && m.byClaude[claudeID] == s.ID {
			delete(m.byClaude, claudeID)
		}
		m.mu.Unlock()

		// An explicit Kill removes the session first, so this only fires
		// when Claude exited on its own.
		if stillTracked && eventHub != nil {
			eventHub.Publish(Event{
				Kind:     evExited,
				PtyID:    s.ID,
				ClaudeID: claudeID,
				Cwd:      s.Cwd,
				Title:    projectTitle(s.Cwd),
				Body:     "Session ended",
			})
		}
	}()

	return s, nil
}

// pushIdle tells subscribers the session went quiet.
func (m *SessionManager) pushIdle(s *Session) {
	m.mu.Lock()
	if cur, ok := m.sessions[s.ID]; !ok || cur != s {
		m.mu.Unlock()
		return
	}
	for _, ch := range s.subs {
		select {
		case ch <- []byte("GOMOTE_IDLE"):
		default:
		}
	}
	m.mu.Unlock()
	m.checkHeuristicWaiting(s.ID)
}

// broadcast appends to the scrollback and fans out to subscribers.
func (m *SessionManager) broadcast(id string, data []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return
	}
	s.out = append(s.out, data...)
	s.lastOutputAt = time.Now()
	if len(s.out) > scrollbackMax {
		s.out = append([]byte(nil), s.out[len(s.out)-scrollbackMax:]...)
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

// Write injects raw terminal input into the session's PTY.
func (m *SessionManager) Write(id string, data []byte) error {
	m.mu.RLock()
	s, ok := m.sessions[id]
	m.mu.RUnlock()
	if !ok {
		return errNoSession
	}
	if s.pty == nil {
		return errNotAttached
	}
	// Input from the phone (or an approval) clears the waiting state.
	var snap *Session
	m.mu.Lock()
	if cur, ok := m.sessions[id]; ok {
		changed := cur.waiting() || cur.lastEvent != ""
		cur.waitingSince = time.Time{}
		cur.waitingKind = ""
		cur.lastEvent = ""
		cur.lastBody = ""
		if changed {
			snap = cur.snapshot()
		}
	}
	m.mu.Unlock()
	_, err := s.pty.Write(data)
	if err == nil {
		m.publishState(snap)
	}
	return err
}

// Resize applies a terminal window size to the session PTY.
func (m *SessionManager) Resize(id string, cols, rows uint16) error {
	m.mu.RLock()
	s, ok := m.sessions[id]
	m.mu.RUnlock()
	if !ok {
		return errNoSession
	}
	if s.pty == nil {
		return errNotAttached
	}
	return pty.Setsize(s.pty, &pty.Winsize{Cols: cols, Rows: rows})
}

// Tail returns up to n bytes of the most recent scrollback.
func (m *SessionManager) Tail(id string, n int) []byte {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[id]
	if !ok || n <= 0 {
		return nil
	}
	out := s.out
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return append([]byte(nil), out...)
}

func (m *SessionManager) List() []*Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Session, 0, len(m.order))
	for _, id := range m.order {
		if s, ok := m.sessions[id]; ok {
			out = append(out, s)
		}
	}
	return out
}

// MarkEvent records a hook-derived transition for a live PTY: a
// permission/question makes the session need the user, a finished event
// makes it idle again.
func (m *SessionManager) MarkEvent(ptyID, kind, body string, at time.Time) {
	if m == nil || ptyID == "" {
		return
	}
	m.mu.Lock()
	s, ok := m.sessions[ptyID]
	if !ok {
		m.mu.Unlock()
		return
	}
	s.lastEvent = kind
	s.lastBody = body
	switch kind {
	case evPermission, evQuestion, evWaiting:
		if s.waitingSince.IsZero() {
			s.waitingSince = at
		}
		s.waitingKind = kind
	default:
		s.waitingSince = time.Time{}
		s.waitingKind = ""
	}
	snap := s.snapshot()
	m.mu.Unlock()

	m.publishState(snap)
}

// PTYView is a live session plus its state.
type PTYView struct {
	*Session
	SessionState
}

// Views returns every live PTY with its derived state.
func (m *SessionManager) Views() []PTYView {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]PTYView, 0, len(m.order))
	for _, id := range m.order {
		s, ok := m.sessions[id]
		if !ok {
			continue
		}
		out = append(out, PTYView{Session: s, SessionState: s.liveState()})
	}
	return out
}

// InboxItem — one session that may need the user, on this device.
type InboxItem struct {
	PtyID    string `json:"pty_id"`
	ClaudeID string `json:"claude_id,omitempty"`
	Cwd      string `json:"cwd"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	SessionState
}

// statePriority orders the inbox: what needs the user comes first.
func statePriority(state string) int {
	switch state {
	case stateNeedsInput:
		return 0
	case stateRunning:
		return 1
	case stateIdle:
		return 2
	default:
		return 3
	}
}

// Inbox lists the live sessions of this device, most urgent first.
func (m *SessionManager) Inbox() []InboxItem {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]InboxItem, 0, len(m.order))
	for _, id := range m.order {
		s, ok := m.sessions[id]
		if !ok {
			continue
		}
		st := s.liveState()
		out = append(out, InboxItem{
			PtyID:        s.ID,
			ClaudeID:     s.ClaudeID,
			Cwd:          s.Cwd,
			Title:        projectTitle(s.Cwd),
			Status:       s.Status,
			SessionState: st,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi, pj := statePriority(out[i].State), statePriority(out[j].State)
		if pi != pj {
			return pi < pj
		}
		return out[i].lastOutput().After(out[j].lastOutput())
	})
	return out
}

// lastOutput is a helper for sorting; zero time sorts last.
func (i InboxItem) lastOutput() time.Time {
	if i.LastOutputAt == nil {
		return time.Time{}
	}
	return *i.LastOutputAt
}

// RunningByClaude maps Claude session id → pty id for live PTYs.
func (m *SessionManager) RunningByClaude() map[string]string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]string, len(m.byClaude))
	for k, v := range m.byClaude {
		out[k] = v
	}
	return out
}

// Kill terminates the session's whole process group and unregisters it.
func (m *SessionManager) Kill(id string) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if !ok {
		m.mu.Unlock()
		return errNoSession
	}
	delete(m.sessions, id)
	newOrder := make([]string, 0, len(m.order))
	for _, o := range m.order {
		if o != id {
			newOrder = append(newOrder, o)
		}
	}
	m.order = newOrder
	if s.ClaudeID != "" && m.byClaude[s.ClaudeID] == s.ID {
		delete(m.byClaude, s.ClaudeID)
	}
	if s.linger != nil {
		s.linger.Stop()
	}
	m.mu.Unlock()

	killGroup(s.Pid)
	if s.cancel != nil {
		s.cancel()
	}
	return nil
}

// pidAlive reports whether a process id still exists.
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if _, err := os.Stat(filepath.Join("/proc", strconv.Itoa(pid))); err == nil {
		return true
	}
	// macOS has no /proc; fall back to signalling.
	return syscall.Kill(pid, 0) == nil
}

// killGroup sends SIGTERM to the process group, escalating to SIGKILL.
func killGroup(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	go func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if !pidAlive(pid) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}()
}

// Subscribe registers a WebSocket client. The client first receives a
// GOMOTE_RESET frame and a scrollback snapshot, then live output.
func (m *SessionManager) Subscribe(id string) (chan []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, errNoSession
	}
	if s.linger != nil {
		s.linger.Stop()
		s.linger = nil
	}
	ch := make(chan []byte, subBuffer)
	ch <- []byte("GOMOTE_RESET")
	if len(s.out) > 0 {
		ch <- append([]byte(nil), s.out...)
	}
	s.subs = append(s.subs, ch)
	return ch, nil
}

// Unsubscribe detaches a viewer. When the last viewer leaves, the PTY is
// kept for DetachGrace and then closed (resume reopens it later).
func (m *SessionManager) Unsubscribe(id string, ch chan []byte) {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if !ok {
		m.mu.Unlock()
		return
	}
	for i, c := range s.subs {
		if c == ch {
			s.subs = append(s.subs[:i], s.subs[i+1:]...)
			break
		}
	}
	if len(s.subs) > 0 || s.linger != nil {
		m.mu.Unlock()
		return
	}
	s.linger = time.AfterFunc(m.DetachGrace, func() {
		m.mu.Lock()
		cur, ok := m.sessions[id]
		empty := ok && cur == s && len(s.subs) == 0
		if ok && cur == s {
			s.linger = nil
		}
		m.mu.Unlock()
		if empty {
			_ = m.Kill(id)
		}
	})
	m.mu.Unlock()
}

func (m *SessionManager) Done() <-chan struct{} { return m.done }

// snapshot clones the session fields needed to publish a state event.
// Callers must hold m.mu.
func (s *Session) snapshot() *Session {
	cp := *s
	return &cp
}

// publishState emits a non-notifying state event so open clients can
// refresh without polling. It is a no-op when the hub is not set.
func (m *SessionManager) publishState(s *Session) {
	if s == nil || eventHub == nil {
		return
	}
	st := s.liveState()
	eventHub.Publish(Event{
		Kind:     evState,
		PtyID:    s.ID,
		ClaudeID: s.ClaudeID,
		Cwd:      s.Cwd,
		Title:    projectTitle(s.Cwd),
		Body:     st.State,
	})
}

var (
	errNoSession = errNotFound{}

	errBadCwd      = errorString("cwd is not a directory")
	errBadClaudeID = errorString("claude session id is required")
	errNotAttached = errorString("session not attached to a PTY")
)

type errNotFound struct{}

func (errNotFound) Error() string { return "session not found" }

type errorString string

func (e errorString) Error() string { return string(e) }

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
