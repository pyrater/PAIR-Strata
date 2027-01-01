// SPDX-License-Identifier: Apache-2.0
//
// config_test exercises the opt-in switch: missing file is disabled, write/read
// round-trips, and the note survives.
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadConfigMissingIsDisabled(t *testing.T) {
	cfg, err := ReadConfig(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if cfg.Enabled {
		t.Fatal("expected disabled by default")
	}
}

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prelogin.json")
	if err := WriteConfig(path, Config{Enabled: true, Note: "enabled by tray"}); err != nil {
		t.Fatalf("write: %v", err)
	}
	cfg, err := ReadConfig(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !cfg.Enabled || cfg.Note != "enabled by tray" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	// No temp file left behind.
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("expected temp file cleaned up")
	}
}

func TestConfigInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, err := ReadConfig(path)
	if err == nil {
		t.Fatal("expected parse error")
	}
}