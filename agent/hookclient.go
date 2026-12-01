package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// runHook is the client Claude invokes from a hook. It posts the payload to
// the loopback listener and always exits 0: a hook must never block Claude,
// even when the agent is down or misconfigured.
func runHook(args []string) int {
	action := "notify"
	if len(args) > 0 && (args[0] == "notify" || args[0] == "stop") {
		action = args[0]
	}

	body, _ := io.ReadAll(io.LimitReader(os.Stdin, hookBodyLimit))
	if len(bytes.TrimSpace(body)) == 0 {
		return 0
	}

	cfg := loadConfig()
	if cfg.BearerToken == "" {
		return 0
	}
	port := cfg.HookPort
	if port == 0 {
		port = defaultHookPort
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/internal/hook?kind=%s", port, action)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0
	}
	req.Header.Set("Authorization", "Bearer "+cfg.BearerToken)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Do(req)
	if err == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	return 0
}

// runInstallHooks merges the two hook entries into Claude's settings.json.
func runInstallHooks(args []string) int {
	fs := flag.NewFlagSet("install-hooks", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "print the resulting settings.json without writing")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = "gomote-agent"
	}
	return mergeHookSettings(*dry, exe)
}

// runUninstallHooks removes only our own entries.
func runUninstallHooks(args []string) int {
	fs := flag.NewFlagSet("uninstall-hooks", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "print the resulting settings.json without writing")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	return removeHookSettings(*dry)
}

func claudeSettingsPath() string {
	if p := os.Getenv("GOMOTE_CLAUDE_SETTINGS"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "settings.json")
}

// hookCommand is the exact string written into settings.json. The --gomote
// marker makes uninstall unambiguous.
func hookCommand(exe, action string) string {
	return fmt.Sprintf("%q hook %s --gomote", exe, action)
}

func mergeHookSettings(dry bool, exe string) int {
	path := claudeSettingsPath()
	root, raw, err := readSettings(path)
	if err != nil {
		log.Printf("install-hooks: %v", err)
		return 1
	}

	changed := false
	if ensureHook(root, "Notification", "notify", exe) {
		changed = true
	}
	if ensureHook(root, "Stop", "stop", exe) {
		changed = true
	}

	if !changed {
		fmt.Println("hooks already installed:", path)
		return 0
	}

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		log.Printf("install-hooks: %v", err)
		return 1
	}
	out = append(out, '\n')

	if dry {
		fmt.Printf("%s\n", out)
		return 0
	}
	if len(raw) > 0 {
		backup := path + ".gomote.bak"
		if _, err := os.Stat(backup); os.IsNotExist(err) {
			if err := os.WriteFile(backup, raw, 0o600); err != nil {
				log.Printf("install-hooks: backup: %v", err)
				return 1
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("install-hooks: %v", err)
		return 1
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		log.Printf("install-hooks: %v", err)
		return 1
	}
	fmt.Println("installed hooks in", path)
	fmt.Println("restart running Claude sessions (or open a new one) to pick them up")
	return 0
}

func removeHookSettings(dry bool) int {
	path := claudeSettingsPath()
	root, _, err := readSettings(path)
	if err != nil {
		log.Printf("uninstall-hooks: %v", err)
		return 1
	}

	changed := removeHook(root, "Notification", "notify")
	if removeHook(root, "Stop", "stop") {
		changed = true
	}
	if !changed {
		fmt.Println("no gomote hooks found in", path)
		return 0
	}

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		log.Printf("uninstall-hooks: %v", err)
		return 1
	}
	out = append(out, '\n')
	if dry {
		fmt.Printf("%s\n", out)
		return 0
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		log.Printf("uninstall-hooks: %v", err)
		return 1
	}
	fmt.Println("removed gomote hooks from", path)
	return 0
}

// readSettings loads settings.json into a generic tree so unknown fields and
// other hooks survive a merge.
func readSettings(path string) (map[string]any, []byte, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]any{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	root := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &root); err != nil {
			return nil, nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
		}
	}
	return root, raw, nil
}

// ensureHook appends our entry unless an equivalent command is present.
func ensureHook(root map[string]any, event, action, exe string) bool {
	hooks, _ := root["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
		root["hooks"] = hooks
	}
	entries, _ := hooks[event].([]any)

	for _, e := range entries {
		entry, _ := e.(map[string]any)
		inner, _ := entry["hooks"].([]any)
		for _, h := range inner {
			hook, _ := h.(map[string]any)
			cmd, _ := hook["command"].(string)
			if isGomoteHook(cmd, action) {
				return false
			}
		}
	}

	entry := map[string]any{
		"hooks": []any{
			map[string]any{"type": "command", "command": hookCommand(exe, action)},
		},
	}
	if event == "Notification" {
		entry["matcher"] = ""
	}
	hooks[event] = append(entries, entry)
	return true
}

// removeHook drops our entries and leaves every other hook untouched.
func removeHook(root map[string]any, event, action string) bool {
	hooks, _ := root["hooks"].(map[string]any)
	if hooks == nil {
		return false
	}
	entries, _ := hooks[event].([]any)
	kept := make([]any, 0, len(entries))
	changed := false

	for _, e := range entries {
		entry, _ := e.(map[string]any)
		inner, _ := entry["hooks"].([]any)
		ours := false
		for _, h := range inner {
			hook, _ := h.(map[string]any)
			cmd, _ := hook["command"].(string)
			if isGomoteHook(cmd, action) {
				ours = true
				break
			}
		}
		if ours {
			changed = true
			continue
		}
		kept = append(kept, e)
	}

	if len(kept) == 0 {
		delete(hooks, event)
	} else {
		hooks[event] = kept
	}
	if len(hooks) == 0 {
		delete(root, "hooks")
	}
	return changed
}

func isGomoteHook(command, action string) bool {
	return strings.Contains(command, "--gomote") &&
		strings.Contains(command, "hook "+action)
}
