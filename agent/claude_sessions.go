package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// claude_sessions — discovery of existing Claude Code sessions on disk.
//
// Claude Code stores sessions as JSONL files:
//   ~/.claude/projects/<encoded-cwd>/<session-id>.jsonl
// Each record carries "cwd", "sessionId", "type" and "message", so we
// read the head of each file instead of decoding the directory name.

// ClaudeSession — one session file on disk.
type ClaudeSession struct {
	ID       string    `json:"id"`
	Project  string    `json:"project"`
	Title    string    `json:"title"`
	Modified time.Time `json:"modified"`
	Size     int64     `json:"size"`
}

// Project — a folder that has Claude sessions.
type Project struct {
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	Count      int       `json:"session_count"`
	LastActive time.Time `json:"last_active"`
}

type claudeCacheEntry struct {
	mod  time.Time
	size int64
	sess ClaudeSession
}

var (
	claudeCacheMu sync.Mutex
	claudeCache   = map[string]claudeCacheEntry{}
)

func claudeDir() string {
	if d := os.Getenv("GOMOTE_CLAUDE_DIR"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

// scanClaudeSessions lists every session file, using a stat-keyed cache
// so repeated app polls stay cheap on large histories.
func scanClaudeSessions() []ClaudeSession {
	root := filepath.Join(claudeDir(), "projects")
	dirs, err := os.ReadDir(root)
	if err != nil {
		return nil
	}

	var out []ClaudeSession
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, d.Name()))
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
				continue
			}
			full := filepath.Join(root, d.Name(), f.Name())
			info, err := f.Info()
			if err != nil {
				continue
			}
			out = append(out, parseCached(full, info.ModTime(), info.Size()))
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out
}

func parseCached(path string, mod time.Time, size int64) ClaudeSession {
	claudeCacheMu.Lock()
	entry, ok := claudeCache[path]
	claudeCacheMu.Unlock()
	if ok && entry.mod.Equal(mod) && entry.size == size {
		return entry.sess
	}

	sess := parseSessionFile(path)
	sess.Modified = mod
	sess.Size = size

	claudeCacheMu.Lock()
	claudeCache[path] = claudeCacheEntry{mod: mod, size: size, sess: sess}
	claudeCacheMu.Unlock()
	return sess
}

type claudeLine struct {
	Type      string          `json:"type"`
	Cwd       string          `json:"cwd"`
	SessionID string          `json:"sessionId"`
	Message   json.RawMessage `json:"message"`
}

// parseSessionFile reads the head of a session file for cwd, session id
// and a human title (first real user message).
func parseSessionFile(path string) ClaudeSession {
	sess := ClaudeSession{
		ID:      strings.TrimSuffix(filepath.Base(path), ".jsonl"),
		Project: "",
		Title:   "",
	}

	f, err := os.Open(path)
	if err != nil {
		return sess
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 256*1024)
	for i := 0; sc.Scan() && i < 40; i++ {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var cl claudeLine
		if json.Unmarshal(line, &cl) != nil {
			continue
		}
		if cl.Cwd != "" {
			sess.Project = cl.Cwd
		}
		if cl.SessionID != "" {
			sess.ID = cl.SessionID
		}
		if sess.Title == "" && cl.Type == "user" {
			if t := messageText(cl.Message); t != "" {
				sess.Title = truncate(strings.TrimSpace(t), 90)
			}
		}
		if sess.Project != "" && sess.Title != "" {
			break
		}
	}
	if sess.Project == "" {
		sess.Project = unknownProject(path)
	}
	return sess
}

// messageText extracts plain text from a Claude message content field
// (string or content-block array). Tool results are ignored.
func messageText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(m.Content, &blocks) == nil {
		for _, b := range blocks {
			if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
				return b.Text
			}
		}
	}
	return ""
}

// unknownProject derives a best-effort path from the encoded dir name.
func unknownProject(file string) string {
	enc := filepath.Base(filepath.Dir(file))
	enc = strings.TrimPrefix(enc, "-")
	return "/" + strings.ReplaceAll(enc, "-", "/")
}

// groupProjects aggregates sessions by project folder, newest first.
func groupProjects(sessions []ClaudeSession) []Project {
	byPath := map[string]*Project{}
	for _, s := range sessions {
		p, ok := byPath[s.Project]
		if !ok {
			p = &Project{Path: s.Project, Name: filepath.Base(s.Project)}
			byPath[s.Project] = p
		}
		p.Count++
		if s.Modified.After(p.LastActive) {
			p.LastActive = s.Modified
		}
	}
	out := make([]Project, 0, len(byPath))
	for _, p := range byPath {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastActive.After(out[j].LastActive) })
	return out
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
