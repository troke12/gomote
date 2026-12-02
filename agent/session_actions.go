package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type sessionAlias struct {
	Alias   string `json:"alias"`
	Pinned  bool   `json:"pinned,omitempty"`
	Updated string `json:"updated,omitempty"`
}

func aliasPath() string {
	return filepath.Join(filepath.Dir(configPath()), "aliases.json")
}

func loadAliases() map[string]sessionAlias {
	b, err := os.ReadFile(aliasPath())
	if err != nil {
		return map[string]sessionAlias{}
	}
	var out map[string]sessionAlias
	if json.Unmarshal(b, &out) != nil {
		return map[string]sessionAlias{}
	}
	if out == nil {
		out = map[string]sessionAlias{}
	}
	return out
}

func saveAliases(m map[string]sessionAlias) error {
	if err := os.MkdirAll(filepath.Dir(aliasPath()), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(aliasPath(), b, 0o644)
}

func resolveAlias(id string) (sessionAlias, bool) {
	m := loadAliases()
	a, ok := m[id]
	if !ok || strings.TrimSpace(a.Alias) == "" {
		return sessionAlias{}, false
	}
	return a, true
}

func findSessionFile(sessionID string) (string, error) {
	root := filepath.Join(claudeDir(), "projects")
	var found string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		base := strings.TrimSuffix(d.Name(), ".jsonl")
		if base == sessionID {
			found = path
			return filepath.SkipAll
		}
		// Parse cached/head only when filename doesn't match.
		sess := parseCached(path, time.Time{}, 0)
		if sess.ID == sessionID {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	if found == "" {
		return "", os.ErrNotExist
	}
	return found, nil
}

// POST /api/projects/sessions/alias {claude_id, alias}
func handleSessionAlias(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClaudeID string `json:"claude_id"`
		Alias    string `json:"alias"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.ClaudeID) == "" {
		http.Error(w, "claude_id is required", http.StatusBadRequest)
		return
	}
	aliases := loadAliases()
	alias := strings.TrimSpace(req.Alias)
	if alias == "" {
		delete(aliases, req.ClaudeID)
	} else {
		aliases[req.ClaudeID] = sessionAlias{Alias: alias, Updated: time.Now().UTC().Format(time.RFC3339)}
	}
	if err := saveAliases(aliases); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// POST /api/projects/sessions/archive {claude_id, confirm}
func handleArchiveSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClaudeID string `json:"claude_id"`
		Confirm  string `json:"confirm"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.ClaudeID) == "" {
		http.Error(w, "claude_id is required", http.StatusBadRequest)
		return
	}
	if req.Confirm != req.ClaudeID && strings.ToUpper(req.Confirm) != "ARCHIVE" {
		http.Error(w, "confirmation required", http.StatusBadRequest)
		return
	}
	path, err := findSessionFile(req.ClaudeID)
	if err != nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	archiveDir := filepath.Join(filepath.Dir(configPath()), "archive")
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	target := filepath.Join(archiveDir, fmt.Sprintf("%d-%s.jsonl", time.Now().Unix(), filepath.Base(path)))
	if err := os.Rename(path, target); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	claudeCacheMu.Lock()
	delete(claudeCache, path)
	claudeCacheMu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "archived_to": target})
}

// GET /api/search?q=...
func handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if q == "" {
		writeJSON(w, map[string]any{"projects": []Project{}, "sessions": []sessionView{}})
		return
	}
	sessions := scanClaudeSessions()
	projects := groupProjects(sessions)
	matchedProjects := make([]Project, 0)
	for _, p := range projects {
		if strings.Contains(strings.ToLower(p.Path), q) || strings.Contains(strings.ToLower(p.Name), q) {
			matchedProjects = append(matchedProjects, p)
		}
	}
	matchedSessions := make([]sessionView, 0)
	for _, s := range sessions {
		title := displayTitle(s)
		if strings.Contains(strings.ToLower(title), q) || strings.Contains(strings.ToLower(s.Project), q) || strings.Contains(strings.ToLower(s.ID), q) {
			view := sessionView{ClaudeSession: s, SessionState: SessionState{State: stateIdle}}
			if live := manager.Attach(s.ID); live != nil {
				view.Running = true
				view.PtyID = live.ID
				view.SessionState = live.liveState()
			}
			view.Title = title
			matchedSessions = append(matchedSessions, view)
		}
	}
	sort.SliceStable(matchedSessions, func(i, j int) bool { return matchedSessions[i].Modified.After(matchedSessions[j].Modified) })
	writeJSON(w, map[string]any{"projects": matchedProjects, "sessions": matchedSessions})
}

func displayTitle(s ClaudeSession) string {
	if a, ok := resolveAlias(s.ID); ok {
		return a.Alias
	}
	return s.Title
}
