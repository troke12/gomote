package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

// Config — agent configuration. JSON file at
// ~/.config/gomote/config.json; env vars override for quick tests.
type Config struct {
	Port        int    `json:"port"`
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

// loadConfig — defaults → config file → env overrides.
func loadConfig() Config {
	c := Config{Port: 8090, ClaudeBin: "claude"}
	c.DeviceName, _ = os.Hostname()

	if data, err := os.ReadFile(configPath()); err == nil {
		var fc Config
		if json.Unmarshal(data, &fc) == nil {
			if fc.Port != 0 {
				c.Port = fc.Port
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
	if c.BearerToken == "" {
		log.Fatal("no bearer token: set bearer_token in ", configPath(), " or GOMOTE_TOKEN")
	}
	return c
}
