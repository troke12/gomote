package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func readSettingsFile(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	root := map[string]any{}
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("settings is not JSON: %v\n%s", err, raw)
	}
	return root
}

func hookEntries(t *testing.T, root map[string]any, event string) []any {
	t.Helper()
	hooks, _ := root["hooks"].(map[string]any)
	entries, _ := hooks[event].([]any)
	return entries
}

func TestInstallHooksMergeAndRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	existing := `{
  "model": "opus",
  "hooks": {
    "PostToolUse": [
      { "matcher": "Edit", "hooks": [ { "type": "command", "command": "myformatter" } ] }
    ]
  }
}`
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOMOTE_CLAUDE_SETTINGS", path)

	if code := mergeHookSettings(false, "/usr/local/bin/gomote-agent"); code != 0 {
		t.Fatalf("install exit = %d", code)
	}
	root := readSettingsFile(t, path)

	if root["model"] != "opus" {
		t.Fatal("unrelated top-level setting lost")
	}
	if n := len(hookEntries(t, root, "Notification")); n != 1 {
		t.Fatalf("Notification hooks = %d", n)
	}
	if n := len(hookEntries(t, root, "Stop")); n != 1 {
		t.Fatalf("Stop hooks = %d", n)
	}
	if n := len(hookEntries(t, root, "PostToolUse")); n != 1 {
		t.Fatal("unrelated hook removed")
	}
	if _, err := os.Stat(path + ".gomote.bak"); err != nil {
		t.Fatal("backup missing")
	}

	// Idempotent: a second install must not duplicate entries.
	if code := mergeHookSettings(false, "/usr/local/bin/gomote-agent"); code != 0 {
		t.Fatalf("second install exit = %d", code)
	}
	root = readSettingsFile(t, path)
	if n := len(hookEntries(t, root, "Notification")); n != 1 {
		t.Fatalf("Notification hooks after reinstall = %d", n)
	}

	if code := removeHookSettings(false); code != 0 {
		t.Fatalf("uninstall exit = %d", code)
	}
	root = readSettingsFile(t, path)
	if n := len(hookEntries(t, root, "Notification")); n != 0 {
		t.Fatalf("Notification hooks left = %d", n)
	}
	if n := len(hookEntries(t, root, "Stop")); n != 0 {
		t.Fatalf("Stop hooks left = %d", n)
	}
	if n := len(hookEntries(t, root, "PostToolUse")); n != 1 {
		t.Fatal("uninstall removed an unrelated hook")
	}
}

func TestInstallHooksDryRunDoesNotWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	original := []byte(`{"hooks":{}}`)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOMOTE_CLAUDE_SETTINGS", path)

	if code := mergeHookSettings(true, "/opt/gomote-agent"); code != 0 {
		t.Fatalf("dry-run exit = %d", code)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(original) {
		t.Fatal("dry-run modified the file")
	}
}

func TestInstallHooksRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOMOTE_CLAUDE_SETTINGS", path)

	if code := mergeHookSettings(false, "/opt/gomote-agent"); code != 1 {
		t.Fatalf("expected failure exit 1, got %d", code)
	}
}
