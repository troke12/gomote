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
}

func configDir() string {
	if x := os.Getenv("GOMOTE_CONFIG_DIR"); x != "" {
		return x
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "gomote", "config.json")
}

// loadConfig — defaults → config file → env overrides.
func loadConfig() Config {
	c := Config{Port: 8090, ClaudeBin: "claude"}
	c.DeviceName, _ = os.Hostname()

	if data, err := os.ReadFile(configDir()); err == nil {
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
		}
	}

	// env overrides (handy during development)
	if t := os.Getenv("GOMOTE_TOKEN"); t != "" {
		c.BearerToken = t
	}
	if c.BearerToken == "" {
		log.Fatal("no bearer token: set bearer_token in ", configDir(), " or GOMOTE_TOKEN")
	}
	return c
}
