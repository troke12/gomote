package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildHookEventPermission(t *testing.T) {
	now := time.Now()
	ev, ok := buildHookEvent(hookPayload{
		SessionID: "abc-123",
		Cwd:       "/home/ocy/gomote",
		Message:   "Claude needs your permission to use Bash",
	}, "notify", nil, now)
	if !ok {
		t.Fatal("event dropped")
	}
	if ev.Kind != evPermission {
		t.Fatalf("kind = %q", ev.Kind)
	}
	if ev.Title != "gomote" {
		t.Fatalf("title = %q", ev.Title)
	}
	if ev.ExpiresAt == nil || ev.ExpiresAt.Sub(now) > approvalTTL+time.Second {
		t.Fatalf("expiry = %v", ev.ExpiresAt)
	}
}

func TestBuildHookEventQuestionAndFinished(t *testing.T) {
	ev, ok := buildHookEvent(hookPayload{
		Cwd:     "/tmp/proj",
		Message: "Which database should I use?",
	}, "notify", nil, time.Now())
	if !ok || ev.Kind != evQuestion {
		t.Fatalf("question: ok=%v kind=%q", ok, ev.Kind)
	}

	ev, ok = buildHookEvent(hookPayload{Cwd: "/tmp/proj"}, "stop", nil, time.Now())
	if !ok || ev.Kind != evFinished {
		t.Fatalf("finished: ok=%v kind=%q", ok, ev.Kind)
	}

	if _, ok := buildHookEvent(hookPayload{StopHookActive: true}, "stop", nil, time.Now()); ok {
		t.Fatal("stop_hook_active must be ignored")
	}
}

func TestHandleHookDropsUnboundFinished(t *testing.T) {
	oldHub, oldManager := eventHub, manager
	eventHub, manager = newEventHub("dev"), nil
	defer func() { eventHub, manager = oldHub, oldManager }()

	srv := httptest.NewServer(http.HandlerFunc(handleHook))
	defer srv.Close()

	post := func(body string) {
		t.Helper()
		resp, err := http.Post(srv.URL+"?kind=stop", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}

	// No PTY of ours: Claude is running in a terminal on the machine itself.
	post(`{"session_id":"local","cwd":"/tmp/x"}`)
	if n := len(eventHub.Since(0, 0)); n != 0 {
		t.Fatalf("unbound finished published %d events", n)
	}

	// A permission prompt from an external session still reaches the phone.
	resp, err := http.Post(
		srv.URL+"?kind=notify", "application/json",
		strings.NewReader(`{"session_id":"local","cwd":"/tmp/x","message":"Claude needs your permission to use Bash"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if n := len(eventHub.Since(0, 0)); n != 1 {
		t.Fatalf("unbound permission published %d events", n)
	}
}

func TestLastToolUseFromTranscript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.jsonl")
	lines := `{"type":"user","message":{"content":"hi"}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/tmp/a.go"}}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"later"},{"type":"tool_use","name":"Bash","input":{"command":"rm -rf node_modules && npm ci"}}]}}
`
	if err := os.WriteFile(path, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	tool, display := lastToolUse(path)
	if tool != "Bash" {
		t.Fatalf("tool = %q", tool)
	}
	if display != "rm -rf node_modules && npm ci" {
		t.Fatalf("display = %q", display)
	}

	if tool, display := lastToolUse(""); tool != "" || display != "" {
		t.Fatal("empty path must return empty")
	}
	if tool, _ := lastToolUse(filepath.Join(t.TempDir(), "missing.jsonl")); tool != "" {
		t.Fatal("missing file must return empty")
	}
}

func TestHookEventCarriesTranscriptCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	line := `{"message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	ev, ok := buildHookEvent(hookPayload{
		SessionID:      "s1",
		Cwd:            "/w",
		Message:        "Claude needs your permission to use Bash",
		TranscriptPath: path,
	}, "notify", nil, time.Now())
	if !ok || ev.Tool != "Bash" || ev.Command != "go test ./..." {
		t.Fatalf("event = %+v", ev)
	}
}
