package main

import (
	"fmt"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// hookPayload is what Claude Code writes to a hook's stdin.
type hookPayload struct {
	SessionID        string `json:"session_id"`
	TranscriptPath   string `json:"transcript_path"`
	Cwd              string `json:"cwd"`
	HookEventName    string `json:"hook_event_name"`
	Message          string `json:"message"`
	NotificationType string `json:"notification_type"`
	StopHookActive   bool   `json:"stop_hook_active"`
}

// hookLimit drops duplicate "finished" events for the same session.
var hookLimit = newPostLimit()
var notifyPol = newNotifyPolicy()

// handleHook accepts a hook event from the loopback listener. It always
// answers 204: a hook must never be able to break Claude.
func handleHook(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("hook: panic: %v", rec)
		}
	}()

	kind := r.URL.Query().Get("kind")
	body, err := readLimited(r)
	if err == nil && len(body) > 0 {
		var p hookPayload
		if json.Unmarshal(body, &p) == nil {
			ev, ok := buildHookEvent(p, kind, manager, time.Now())
			if ok {
				if ev.Kind == evFinished && ev.PtyID == "" {
					// Claude running in the user's own terminal. Pinging the
					// phone after every turn would be noise; permission and
					// question events are still worth delivering.
					ok = false
				}
				if ev.Kind == evFinished && !hookLimit.allow(p.SessionID, 30*time.Second) {
					ok = false
				}
			}
			if ok {
				if ev.Kind == evFinished {
					if summary, ok := gitDiffSummary(ev.Cwd, 2*time.Second); ok && summary != nil && (summary.FilesChanged > 0 || summary.Stat != "") {
						ev.FilesChanged = summary.FilesChanged
						ev.Insertions = summary.Insertions
						ev.Deletions = summary.Deletions
						ev.DiffStat = summary.Stat
						ev.Body = fmt.Sprintf("Claude finished — %d files, +%d -%d", summary.FilesChanged, summary.Insertions, summary.Deletions)
					}
					key := p.SessionID
					if key == "" {
						key = ev.PtyID
					}
					if allowed, folded := notifyPol.allowFinished(key, time.Now()); !allowed {
						ok = false
					} else if folded > 0 {
						eventHub.Publish(Event{Kind: "summary", Title: "GoMote", Body: fmt.Sprintf("%d finished notifications were folded", folded), CreatedAt: time.Now().UTC()})
					}
				}
			}
			if ok {
				published := eventHub.Publish(ev)
				if manager != nil {
					manager.noteHookForSession(published.PtyID, published.CreatedAt)
				}
				// The session state mirrors what Claude is doing: a
				// permission or question means it waits for the user.
				manager.MarkEvent(published.PtyID, published.Kind, published.Body, published.CreatedAt)
				log.Printf("hook: %s %s/%s %q", published.Kind,
					published.Title, published.ClaudeID, published.Body)
			}
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// buildHookEvent normalises a hook payload into an Event. ok is false when
// the payload carries nothing actionable.
func buildHookEvent(p hookPayload, kind string, m *SessionManager, now time.Time) (Event, bool) {
	isStop := kind == "stop" || p.HookEventName == "Stop"
	cwd := p.Cwd
	title := projectTitle(cwd)

	var live *Session
	if m != nil && p.SessionID != "" {
		live = m.Attach(p.SessionID)
	}
	if live != nil {
		cwd = live.Cwd
		title = projectTitle(live.Cwd)
	}

	ev := Event{
		ClaudeID:  p.SessionID,
		Cwd:       cwd,
		Title:     title,
		CreatedAt: now.UTC(),
	}
	if live != nil {
		ev.PtyID = live.ID
	}

	if isStop {
		if p.StopHookActive {
			return Event{}, false // Claude is already continuing; not idle
		}
		ev.Kind = evFinished
		ev.Body = "Claude finished"
		return ev, true
	}

	body := strings.TrimSpace(p.Message)
	if body == "" {
		body = "Claude needs your attention"
	}
	ev.Body = body
	ev.Kind = evQuestion

	lowerType := strings.ToLower(p.NotificationType)
	lowerBody := strings.ToLower(body)
	if strings.Contains(lowerType, "permission") || strings.Contains(lowerBody, "permission") ||
		strings.Contains(lowerBody, "approve") {
		ev.Kind = evPermission
		ev.Tool, ev.Command = lastToolUse(p.TranscriptPath)
		exp := now.UTC().Add(approvalTTL)
		ev.ExpiresAt = &exp
	}

	return ev, true
}

// projectTitle is the folder name shown in notifications.
func projectTitle(cwd string) string {
	if cwd == "" {
		return "session"
	}
	name := filepath.Base(filepath.Clean(cwd))
	if name == "." || name == string(filepath.Separator) {
		return cwd
	}
	return name
}

// lastToolUse reads the tail of the transcript and returns the most recent
// tool call so a permission notification can show the actual command.
func lastToolUse(path string) (tool, display string) {
	if path == "" {
		return "", ""
	}
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()

	const tail = 64 << 10
	info, err := f.Stat()
	if err != nil {
		return "", ""
	}
	offset := info.Size() - tail
	if offset < 0 {
		offset = 0
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return "", ""
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return "", ""
	}

	lines := strings.Split(string(data), "\n")
	if offset > 0 && len(lines) > 0 {
		lines = lines[1:] // first line is a partial record
	}
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		var rec struct {
			Message struct {
				Content []struct {
					Type  string          `json:"type"`
					Name  string          `json:"name"`
					Input json.RawMessage `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &rec) != nil {
			continue
		}
		for j := len(rec.Message.Content) - 1; j >= 0; j-- {
			c := rec.Message.Content[j]
			if c.Type != "tool_use" {
				continue
			}
			return c.Name, toolDisplay(c.Input)
		}
	}
	return "", ""
}

// toolDisplay picks the most useful field of a tool_use input.
func toolDisplay(raw json.RawMessage) string {
	var in struct {
		Command  string `json:"command"`
		FilePath string `json:"file_path"`
		Path     string `json:"path"`
		URL      string `json:"url"`
		Pattern  string `json:"pattern"`
		Query    string `json:"query"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return ""
	}
	for _, v := range []string{in.Command, in.FilePath, in.Path, in.URL, in.Pattern, in.Query} {
		if v != "" {
			return truncate(strings.TrimSpace(v), 240)
		}
	}
	return ""
}
