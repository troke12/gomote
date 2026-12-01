package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// defaultHookPort is loopback-only; it never listens on the tailnet.
const defaultHookPort = 8091

// Config — agent configuration. JSON file at
// ~/.config/gomote/config.json; env vars override for quick tests.
type Config struct {
	Port        int    `json:"port"`
	HookPort    int    `json:"hook_port"`
	BearerToken string `json:"bearer_token"`
	DeviceName  string `json:"device_name"`
	ClaudeBin   string `json:"claude_bin"`
	Bind        string `json:"bind"` // tailnet IP; empty = auto-detect

	// SkipPermissions launches Claude with --dangerously-skip-permissions
	// and IS_SANDBOX=1. Defaults to true; set false in config to get
	// interactive permission prompts back.
	SkipPermissions *bool `json:"skip_permissions,omitempty"`
}

func configPath() string {
	if x := os.Getenv("GOMOTE_CONFIG_FILE"); x != "" {
		return x
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "gomote", "config.json")
}

// loadConfig — defaults → config file → env overrides. Never fatal:
// subcommands such as `hook` must be able to fail silently.
func loadConfig() Config {
	c := Config{Port: 8090, HookPort: defaultHookPort, ClaudeBin: "claude"}
	c.DeviceName, _ = os.Hostname()

	if data, err := os.ReadFile(configPath()); err == nil {
		var fc Config
		if json.Unmarshal(data, &fc) == nil {
			if fc.Port != 0 {
				c.Port = fc.Port
			}
			if fc.HookPort != 0 {
				c.HookPort = fc.HookPort
			}
			if fc.BearerToken != "" {
				c.BearerToken = fc.BearerToken
			}
			if fc.ClaudeBin != "" {
				c.ClaudeBin = fc.ClaudeBin
			}
			if fc.DeviceName != "" {
				c.DeviceName = fc.DeviceName
			}
			if fc.Bind != "" {
				c.Bind = fc.Bind
			}
			if fc.SkipPermissions != nil {
				c.SkipPermissions = fc.SkipPermissions
			}
		}
	}

	// env overrides (handy during development)
	if t := os.Getenv("GOMOTE_TOKEN"); t != "" {
		c.BearerToken = t
	}
	if b := os.Getenv("GOMOTE_BIND"); b != "" {
		c.Bind = b
	}
	if p := os.Getenv("GOMOTE_HOOK_PORT"); p != "" {
		if n, err := parseInt(p); err == nil {
			c.HookPort = n
		}
	}
	return c
}

// validate is checked by the server only.
func (c Config) validate() error {
	if c.BearerToken == "" {
		return fmt.Errorf("no bearer token: set bearer_token in %s or GOMOTE_TOKEN", configPath())
	}
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port %d", c.Port)
	}
	if c.HookPort <= 0 || c.HookPort > 65535 {
		return fmt.Errorf("invalid hook_port %d", c.HookPort)
	}
	if c.HookPort == c.Port {
		return fmt.Errorf("hook_port must differ from port (%d)", c.Port)
	}
	return nil
}

func parseInt(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}
