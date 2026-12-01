package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeSession creates a minimal Claude Code JSONL session file.
func writeSession(t *testing.T, root, dir, id, cwd, text string) {
	t.Helper()
	full := filepath.Join(root, "projects", dir)
	if err := os.MkdirAll(full, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","cwd":"` + cwd + `","sessionId":"` + id +
		`","message":{"role":"user","content":[{"type":"text","text":"` + text + `"}]}}` + "\n"
	if err := os.WriteFile(filepath.Join(full, id+".jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanGroupAndParseSessions(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GOMOTE_CLAUDE_DIR", root)

	writeSession(t, root, "-home-ocy-proj", "abc-123", "/home/ocy/proj", "fix the login bug")
	writeSession(t, root, "-home-ocy-proj", "def-456", "/home/ocy/proj", "write the docs")
	writeSession(t, root, "-home-ocy-other", "ghi-789", "/home/ocy/other", "deploy it")

	sessions := scanClaudeSessions()
	if len(sessions) != 3 {
		t.Fatalf("expected 3 sessions, got %d", len(sessions))
	}

	var found bool
	for _, s := range sessions {
		if s.ID == "abc-123" {
			found = true
			if s.Project != "/home/ocy/proj" {
				t.Errorf("project = %q", s.Project)
			}
			if s.Title != "fix the login bug" {
				t.Errorf("title = %q", s.Title)
			}
		}
	}
	if !found {
		t.Fatal("session abc-123 not discovered")
	}

	projects := groupProjects(sessions)
	if len(projects) != 2 {
		t.Fatalf("expected 2 projects, got %d", len(projects))
	}
	for _, p := range projects {
		if p.Path == "/home/ocy/proj" && p.Count != 2 {
			t.Errorf("expected 2 sessions in proj, got %d", p.Count)
		}
	}
}
