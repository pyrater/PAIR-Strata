// SPDX-License-Identifier: Apache-2.0
//
// config is the opt-in switch for the pre-login worker. It is a tiny JSON file
// in the desktop's user-data directory so the tray and the worker agree on one
// source of truth. There are no passwords and no secrets here — only the enabled
// flag and an optional operator note. The paired identity itself lives in the
// cluster directory and is never copied into this file.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config is the persisted opt-in state. Enabled gates whether the worker serves;
// the worker also honours a live "off" command so an operator can stop it without
// uninstalling.
type Config struct {
	// Enabled is the opt-in switch written by the tray / installer.
	Enabled bool `json:"enabled"`
	// Note is an optional human-readable reason (e.g. who enabled it). Never
	// carries a secret.
	Note string `json:"note,omitempty"`
}

// ReadConfig loads the config. A missing file is treated as disabled (the safe
// default for an opt-in feature) rather than an error.
func ReadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Config{Enabled: false}, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return &cfg, nil
}

// WriteConfig persists the config atomically: write a temp file in the same
// directory, then rename over the target so a concurrent reader never sees a
// half-written file.
func WriteConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("commit config: %w", err)
	}
	return nil
}