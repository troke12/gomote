package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
)

// persist — session records survive agent restarts (T9).
// The state file lives under ~/.local/state/gomote/sessions.json.
// Callers must hold m.mu; persist() takes no locks itself.

func stateDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "gomote")
}

func statePath() string { return filepath.Join(stateDir(), "sessions.json") }

// persist writes the current sessions to disk (called under m.mu).
func (m *SessionManager) persist() {
	if err := os.MkdirAll(stateDir(), 0o755); err != nil {
		return
	}
	list := make([]*Session, 0, len(m.order))
	for _, id := range m.order {
		if s, ok := m.sessions[id]; ok {
			list = append(list, s)
		}
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(statePath(), data, 0o644)
}

// restore loads sessions saved before an agent restart. Processes whose
// PID is no longer alive are pruned. Call before serving requests.
func (m *SessionManager) restore() {
	data, err := os.ReadFile(statePath())
	if err != nil {
		return
	}
	var saved []*Session
	if json.Unmarshal(data, &saved) != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range saved {
		if pidAlive(s.Pid) {
			s.Status = "running"
			m.sessions[s.ID] = s
			m.order = append(m.order, s.ID)
		}
	}
}

// pidAlive reports whether a process id still exists.
func pidAlive(pid int) bool {
	if pid == 0 {
		return false
	}
	_, err := os.Stat(filepath.Join("/proc", strconv.Itoa(pid)))
	return err == nil
}
