package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newTestManager isolates state on disk and uses sh as the child binary.
func newTestManager(t *testing.T) *SessionManager {
	t.Helper()
	m := NewSessionManager("/bin/sh")
	if _, err := ptyAvailable(); err != nil {
		t.Skip("pty unavailable:", err)
	}
	return m
}

func ptyAvailable() (bool, error) {
	m := NewSessionManager("/bin/true")
	s, err := m.Spawn("", "")
	if err != nil {
		return false, err
	}
	_ = m.Kill(s.ID)
	return true, nil
}

func waitFor(t *testing.T, ch chan []byte, substr string, timeout time.Duration) {
	t.Helper()
	deadline := time.After(timeout)
	var got strings.Builder
	for {
		select {
		case b := <-ch:
			got.Write(b)
			if strings.Contains(got.String(), substr) {
				return
			}
		case <-deadline:
			t.Fatalf("timeout waiting for %q; got %q", substr, got.String())
		}
	}
}

func TestSpawnReplayAndKill(t *testing.T) {
	m := newTestManager(t)

	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	if len(m.List()) != 1 {
		t.Fatalf("expected 1 session, got %d", len(m.List()))
	}

	ch, err := m.Subscribe(s.ID)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if first := <-ch; string(first) != "GOMOTE_RESET" {
		t.Fatalf("expected GOMOTE_RESET first, got %q", first)
	}

	if err := m.Write(s.ID, []byte("echo gomote-ok\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	waitFor(t, ch, "gomote-ok", 5*time.Second)

	if err := m.Kill(s.ID); err != nil {
		t.Fatalf("kill: %v", err)
	}
	if len(m.List()) != 0 {
		t.Fatalf("kill left sessions behind: %d", len(m.List()))
	}

	// The process group must die too.
	deadline := time.Now().Add(4 * time.Second)
	for pidAlive(s.Pid) {
		if time.Now().After(deadline) {
			t.Fatalf("pid %d still alive after kill", s.Pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestScrollbackReplaysToLateSubscriber(t *testing.T) {
	m := newTestManager(t)
	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)

	if err := m.Write(s.ID, []byte("echo late-subscriber\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	time.Sleep(500 * time.Millisecond) // let the pump fill scrollback

	ch, err := m.Subscribe(s.ID)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	if reset := <-ch; string(reset) != "GOMOTE_RESET" {
		t.Fatalf("expected GOMOTE_RESET, got %q", reset)
	}
	snapshot := <-ch
	if !strings.Contains(string(snapshot), "late-subscriber") {
		t.Fatalf("scrollback missing output: %q", snapshot)
	}
}

func TestResize(t *testing.T) {
	m := newTestManager(t)
	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)

	if err := m.Resize(s.ID, 120, 40); err != nil {
		t.Fatalf("resize: %v", err)
	}
	if err := m.Resize("nope", 80, 24); err != errNoSession {
		t.Fatalf("expected errNoSession, got %v", err)
	}
}

func TestSpawnRejectsBadCwd(t *testing.T) {
	m := newTestManager(t)
	if _, err := m.Spawn("/definitely/not/a/dir", ""); err != errBadCwd {
		t.Fatalf("expected errBadCwd, got %v", err)
	}
}

func TestTicketStore(t *testing.T) {
	ts := newTicketStore()
	tk, _ := ts.issue()
	if !ts.consume(tk) {
		t.Fatal("fresh ticket must be accepted")
	}
	if ts.consume(tk) {
		t.Fatal("ticket must be single-use")
	}
	if ts.consume("") {
		t.Fatal("empty ticket must be rejected")
	}
}

func TestSkipPermissionsLaunch(t *testing.T) {
	m := NewSessionManager("claude")

	args, env := m.launchSpec([]string{"--resume", "abc"})
	if len(args) != 2 || args[0] != "--resume" {
		t.Fatalf("default launch must not change args: %v", args)
	}
	if len(env) != 0 {
		t.Fatalf("default launch must not add env: %v", env)
	}

	m.SetSkipPermissions(true)
	args, env = m.launchSpec([]string{"--resume", "abc"})
	if len(args) != 3 || args[0] != "--dangerously-skip-permissions" {
		t.Fatalf("skip-permissions missing from args: %v", args)
	}
	if len(env) != 1 || env[0] != "IS_SANDBOX=1" {
		t.Fatalf("IS_SANDBOX missing from env: %v", env)
	}
}

func TestSpawnAppliesDangerousMode(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fake-claude")
	script := "#!/bin/sh\necho \"SANDBOX=$IS_SANDBOX ARGS=$*\"\nsleep 5\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	m := newTestManager(t)
	m.claudeBin = bin
	m.SetSkipPermissions(true)

	s, err := m.Spawn("", "")
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	defer m.Kill(s.ID)

	ch, err := m.Subscribe(s.ID)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	<-ch // GOMOTE_RESET
	waitFor(t, ch, "SANDBOX=1 ARGS=--dangerously-skip-permissions", 5*time.Second)
}
