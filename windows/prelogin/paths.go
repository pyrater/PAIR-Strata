// SPDX-License-Identifier: Apache-2.0
//
// paths resolves the on-disk locations the pre-login worker shares with the
// desktop app. The desktop stores its per-user data under
// %LOCALAPPDATA%\Nvidia Corporation\Personal AI Router (see path.ts), and the
// cluster identity lives in <userData>\cluster. The pre-login worker must find
// the exact same directories so it reuses the existing paired identity instead
// of creating a second one.
//
// Everything is resolved from the environment so the worker is testable on any
// host: PAIR_PRELOGIN_USERDATA overrides the user-data directory, and the
// cluster/resources paths are derived from it. No absolute path is hard-coded.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// appOrg and appDataDir mirror the desktop's app.getPath('userData') layout on
// Windows: %LOCALAPPDATA%/<AppOrg>/<AppDataDir>. Keep these in sync with
// src/shared/constants/app.ts and src/electron/path.ts.
const (
	appOrg     = "Nvidia Corporation"
	appDataDir = "Personal AI Router"

	// OwnerFileName is the single-owner lock the pre-login worker holds while it
	// is serving, and the desktop reads to decide when it is safe to take over.
	OwnerFileName = "prelogin-owner.json"
	// ConfigFileName is the opt-in switch the tray writes and the worker reads.
	ConfigFileName = "prelogin.json"
	// CommandFileName carries one-shot operator commands (off/stop) the worker
	// polls; it is removed after the worker consumes it.
	CommandFileName = "prelogin-command.json"
	// HandoffFileName is written by the desktop to request the handoff. It is
	// removed after the worker consumes it.
	HandoffFileName = "prelogin-handoff.json"
	// IdleConfigFileName is the desktop idle engine's persisted config; the
	// pre-login worker reads it to preserve the same GPU/VRAM/manual protections.
	IdleConfigFileName = "idle-engines.json"
)

// Paths bundles every resolved location the worker uses.
type Paths struct {
	// UserData is the desktop's per-user data directory.
	UserData string
	// Cluster is <UserData>/cluster — the paired identity (clustertrust mesh).
	Cluster string
	// Resources is the directory holding the sibling worker binaries
	// (pair-worker-link.exe, pair-gpu-sample.exe, nvpair-ui-broker.exe). It
	// defaults to the directory of the running executable.
	Resources string

	ownerFile   string
	configFile  string
	commandFile string
	handoffFile string
	idleFile    string
}

// ResolvePaths builds a Paths value. It reads the environment so the worker and
// its tests can run on any host without a real %LOCALAPPDATA%.
//
//   - PAIR_PRELOGIN_USERDATA overrides the user-data directory (tests, custom
//     installs, or running the worker as a service account that must point at a
//     specific user profile).
//   - Otherwise LOCALAPPDATA is used with the desktop's org/app subdirectories.
//   - PAIR_PRELOGIN_RESOURCES overrides the resources directory; otherwise it is
//     the directory of the running executable.
func ResolvePaths() (*Paths, error) {
	userData, err := resolveUserData()
	if err != nil {
		return nil, err
	}
	resources, err := resolveResources()
	if err != nil {
		return nil, err
	}
	p := &Paths{
		UserData:    userData,
		Cluster:     filepath.Join(userData, "cluster"),
		Resources:   resources,
		ownerFile:   filepath.Join(userData, OwnerFileName),
		configFile:  filepath.Join(userData, ConfigFileName),
		commandFile: filepath.Join(userData, CommandFileName),
		handoffFile: filepath.Join(userData, HandoffFileName),
		idleFile:    filepath.Join(userData, IdleConfigFileName),
	}
	return p, nil
}

func resolveUserData() (string, error) {
	if override := os.Getenv("PAIR_PRELOGIN_USERDATA"); override != "" {
		return override, nil
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		// HOME is a reasonable fallback for non-Windows hosts and for tests.
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			local = filepath.Join(home, ".local", "share")
		}
	}
	if local == "" {
		return "", fmt.Errorf("cannot resolve user data directory: set PAIR_PRELOGIN_USERDATA or LOCALAPPDATA")
	}
	return filepath.Join(local, appOrg, appDataDir), nil
}

func resolveResources() (string, error) {
	if override := os.Getenv("PAIR_PRELOGIN_RESOURCES"); override != "" {
		return override, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("cannot resolve resources directory: %w", err)
	}
	dir := filepath.Dir(exe)
	// When running from a Go test binary the executable is not the app install
	// directory; fall back to the working directory so sibling lookups still make
	// sense in that context.
	if runtime.GOOS == "windows" {
		return dir, nil
	}
	return dir, nil
}

// OwnerPath, ConfigPath, CommandPath, HandoffPath and IdlePath expose the file
// locations. They are pure joins of already-resolved directories.
func (p *Paths) OwnerPath() string   { return p.ownerFile }
func (p *Paths) ConfigPath() string  { return p.configFile }
func (p *Paths) CommandPath() string { return p.commandFile }
func (p *Paths) HandoffPath() string { return p.handoffFile }
func (p *Paths) IdlePath() string    { return p.idleFile }

// Sibling returns the path of a binary that ships next to this executable
// (pair-worker-link.exe, pair-gpu-sample.exe, nvpair-ui-broker.exe).
func (p *Paths) Sibling(name string) string {
	return filepath.Join(p.Resources, name)
}