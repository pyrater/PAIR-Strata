// SPDX-License-Identifier: Apache-2.0
//
// paths_test exercises path resolution from the environment, so the worker finds
// the desktop's user-data and cluster directories on any host.
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePathsFromEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PAIR_PRELOGIN_USERDATA", dir)
	t.Setenv("PAIR_PRELOGIN_RESOURCES", dir)
	p, err := ResolvePaths()
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if p.UserData != dir {
		t.Fatalf("userData = %q, want %q", p.UserData, dir)
	}
	if p.Cluster != filepath.Join(dir, "cluster") {
		t.Fatalf("cluster = %q", p.Cluster)
	}
	if p.OwnerPath() != filepath.Join(dir, OwnerFileName) {
		t.Fatalf("owner path = %q", p.OwnerPath())
	}
	if p.Sibling("pair-worker-link.exe") != filepath.Join(dir, "pair-worker-link.exe") {
		t.Fatalf("sibling = %q", p.Sibling("pair-worker-link.exe"))
	}
}

func TestResolvePathsFromLocalAppData(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PAIR_PRELOGIN_USERDATA", "")
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("PAIR_PRELOGIN_RESOURCES", dir)
	p, err := ResolvePaths()
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	want := filepath.Join(dir, appOrg, appDataDir)
	if p.UserData != want {
		t.Fatalf("userData = %q, want %q", p.UserData, want)
	}
}

func TestResolvePathsNoHome(t *testing.T) {
	t.Setenv("PAIR_PRELOGIN_USERDATA", "")
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PAIR_PRELOGIN_RESOURCES", t.TempDir())
	p, err := ResolvePaths()
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if p.UserData == "" {
		t.Fatal("expected fallback user data")
	}
	// HOME fallback nests under .local/share.
	if !filepath.IsAbs(p.UserData) {
		t.Fatalf("expected absolute path, got %q", p.UserData)
	}
}

func TestHostname(t *testing.T) {
	if hostname() == "" {
		t.Fatal("expected non-empty hostname")
	}
	// Ensure os.Hostname is usable.
	if _, err := os.Hostname(); err != nil {
		t.Fatalf("hostname: %v", err)
	}
}