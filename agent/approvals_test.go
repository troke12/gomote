package main

import (
	"testing"
	"time"
)

func TestPromptOnScreen(t *testing.T) {
	cases := []struct {
		name string
		tail string
		want bool
	}{
		{"proceed", "Do you want to proceed?\n❯ 1. Yes\n  2. No", true},
		{"ansi", "\x1b[1mDo you want to proceed?\x1b[0m", true},
		{"allow", "Allow Bash to run rm -rf node_modules?", true},
		{"menu only", "❯ 1. Yes  2. Yes, and don't ask again  3. No", true},
		{"shell prompt", "ocy@wsl:~/gomote$ ", false},
		{"empty", "", false},
		{"plain output", "tests passed\n", false},
	}
	for _, c := range cases {
		if got := promptOnScreen([]byte(c.tail)); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func waitPrompt(t *testing.T, m *SessionManager, id string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if promptOnScreen(m.Tail(id, 8<<10)) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("prompt never appeared in scrollback")
}

func TestApproveGuard(t *testing.T) {
	m := newTestManager(t)
	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)

	hub := newEventHub("test")
	now := time.Now()
	exp := now.Add(approvalTTL)

	// No prompt on screen yet: must refuse.
	first := hub.Publish(Event{
		Kind: evPermission, PtyID: s.ID, ClaudeID: "c1",
		CreatedAt: now, ExpiresAt: &exp,
	})
	if err := m.Approve(s.ID, first.ID, true, hub); err != errStalePrompt {
		t.Fatalf("expected errStalePrompt, got %v", err)
	}

	// Put the prompt on screen (the tty echoes our input).
	if err := m.Write(s.ID, []byte("Do you want to proceed?\n")); err != nil {
		t.Fatal(err)
	}
	waitPrompt(t, m, s.ID)

	ev := hub.Publish(Event{
		Kind: evPermission, PtyID: s.ID, ClaudeID: "c1",
		CreatedAt: time.Now(), ExpiresAt: &exp,
	})
	if err := m.Approve(s.ID, ev.ID, true, hub); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if err := m.Approve(s.ID, ev.ID, true, hub); err != errAlreadyAnswered {
		t.Fatalf("second approve: %v", err)
	}

	// Wrong session binding is rejected before anything is written.
	if err := m.Approve("someone-else", ev.ID, true, hub); err != errStaleEvent {
		t.Fatalf("wrong pty: %v", err)
	}

	// Expired events are rejected.
	old := hub.Publish(Event{
		Kind: evPermission, PtyID: s.ID, ClaudeID: "c1",
		CreatedAt: time.Now().Add(-time.Minute), ExpiresAt: &exp,
	})
	if err := m.Approve(s.ID, old.ID, true, hub); err != errStaleEvent {
		t.Fatalf("expired: %v", err)
	}

	// A question event cannot be approved.
	q := hub.Publish(Event{Kind: evQuestion, PtyID: s.ID, CreatedAt: time.Now()})
	if err := m.Approve(s.ID, q.ID, true, hub); err != errStaleEvent {
		t.Fatalf("question approve: %v", err)
	}
}

func TestApproveDenyAndAnswer(t *testing.T) {
	m := newTestManager(t)
	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)

	hub := newEventHub("test")
	exp := time.Now().Add(approvalTTL)
	ev := hub.Publish(Event{
		Kind: evPermission, PtyID: s.ID, CreatedAt: time.Now(), ExpiresAt: &exp,
	})
	_ = m.Write(s.ID, []byte("Do you want to proceed?\n"))
	waitPrompt(t, m, s.ID)

	if err := m.Approve(s.ID, ev.ID, false, hub); err != nil {
		t.Fatalf("deny: %v", err)
	}
	if err := m.Answer(s.ID, "hello", true); err != nil {
		t.Fatalf("answer: %v", err)
	}
}
