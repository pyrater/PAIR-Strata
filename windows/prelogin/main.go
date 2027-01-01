// SPDX-License-Identifier: Apache-2.0
//
// pair-prelogin is the opt-in Windows pre-login PAIR backend. It runs as a
// scheduled task that starts at boot and serves PAIR before any interactive
// session exists, reusing the desktop's paired identity and idle protections, and
// hands off safely to the desktop on login.
//
// Subcommands:
//
//	run        serve (used by the scheduled task)
//	install    register the scheduled task
//	uninstall  remove the scheduled task
//	status     report the task and owner state
//	enable     turn the opt-in switch on
//	disable    turn the opt-in switch off
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

// Version is set at build time via -ldflags "-X main.Version=...".
var Version = "dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "run":
		err = cmdRun(args)
	case "install":
		err = cmdInstall(args)
	case "uninstall":
		err = cmdUninstall(args)
	case "status":
		err = cmdStatus(args)
	case "enable":
		err = cmdEnable(args)
	case "disable":
		err = cmdDisable(args)
	case "version", "-v", "--version":
		fmt.Println("pair-prelogin", Version)
		return
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `pair-prelogin %s — opt-in Windows pre-login PAIR backend

Usage:
  pair-prelogin run                 serve (scheduled task entrypoint)
  pair-prelogin install [-user U] [-password P]   register the scheduled task
  pair-prelogin uninstall           remove the scheduled task
  pair-prelogin status              report task and owner state
  pair-prelogin enable              turn the opt-in switch on
  pair-prelogin disable             turn the opt-in switch off
  pair-prelogin version             print the version
`, Version)
}

// resolvePathsAndConfig loads the paths and config, exiting on error.
func resolvePathsAndConfig() (*Paths, *Config) {
	paths, err := ResolvePaths()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	cfg, err := ReadConfig(paths.ConfigPath())
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	return paths, cfg
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	logLevel := fs.String("log-level", "info", "log level")
	_ = logLevel
	fs.Parse(args)

	paths, cfg := resolvePathsAndConfig()
	if !cfg.Enabled {
		fmt.Println("pre-login worker is disabled; enable it with: pair-prelogin enable")
		return nil
	}

	// Build the worker from real dependencies.
	owner := NewOwnerLock(paths.OwnerPath(), 15*time.Second)
	idleCfg, _ := ReadIdleConfig(paths.IdlePath())
	idle := NewIdleGuard(idleCfg, &ExecGPUSampler{Exe: paths.Sibling("pair-gpu-sample.exe"), PID: os.Getpid(), Timeout: 5 * time.Second})
	broker := &ProcBroker{
		Exe: paths.Sibling("nvpair-ui-broker.exe"),
		WorkerPaths: map[string]string{
			"--scanner-path":          paths.Sibling("nvpair-node-scanner.exe"),
			"--node-info-path":        paths.Sibling("nvpair-node-info.exe"),
			"--proxy-path":            paths.Sibling("nvpair-proxy.exe"),
			"--workload-manager-path": paths.Sibling("nvpair-workload-manager.exe"),
			"--cluster-manager-path":  paths.Sibling("nvpair-cluster-manager.exe"),
			"--settings-path":         paths.Sibling("nvpair-node-settings.exe"),
			"--manual-nodes-path":     paths.Sibling("nvpair-manual-nodes.exe"),
			"--engine-manager-path":   paths.Sibling("nvpair-engine-manager.exe"),
			"--errors-path":           paths.Sibling("nvpair-errors.exe"),
			"--scheduler-path":        paths.Sibling("nvpair-job-scheduler.exe"),
		},
		ReadyTimeout: 15 * time.Second,
	}
	icarus := &ExecIcarus{LinkExe: paths.Sibling("pair-worker-link.exe"), ClusterDir: paths.Cluster, Timeout: 10 * time.Second}
	net := ProberFunc(func() (bool, error) { return networkReachable() })

	w := NewWorker(WorkerDeps{
		Paths:   paths,
		Owner:   owner,
		Broker:  broker,
		Icarus:  icarus,
		Session: NewSessionSource(),
		Net:     net,
		Idle:    idle,
		Log:     func(format string, args ...any) { fmt.Printf(format+"\n", args...) },
	})

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	return w.Run(ctx)
}

func cmdInstall(args []string) error {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	user := fs.String("user", "", "account the task runs as")
	password := fs.String("password", "", "account password (transient; not stored in config)")
	fs.Parse(args)

	paths, _ := resolvePathsAndConfig()
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable: %w", err)
	}
	if *user == "" {
		*user = defaultUser()
	}
	return Install(ExecRunner{}, InstallOptions{
		User:      *user,
		Password:  *password,
		ExePath:   exe,
		BackupDir: paths.UserData,
	})
}

func cmdUninstall(args []string) error {
	fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
	fs.Parse(args)
	return Uninstall(ExecRunner{})
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	fs.Parse(args)

	paths, cfg := resolvePathsAndConfig()
	task, _ := Status(ExecRunner{})
	owner, _ := NewOwnerLock(paths.OwnerPath(), 15*time.Second).Read()

	out := map[string]any{
		"version":     Version,
		"enabled":     cfg.Enabled,
		"taskExists":  task != nil && task.Exists,
		"owner":       owner,
		"userData":    paths.UserData,
		"clusterDir":  paths.Cluster,
	}
	data, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(data))
	return nil
}

func cmdEnable(args []string) error {
	fs := flag.NewFlagSet("enable", flag.ExitOnError)
	note := fs.String("note", "", "optional note")
	fs.Parse(args)
	paths, _ := resolvePathsAndConfig()
	return WriteConfig(paths.ConfigPath(), Config{Enabled: true, Note: *note})
}

func cmdDisable(args []string) error {
	fs := flag.NewFlagSet("disable", flag.ExitOnError)
	fs.Parse(args)
	paths, _ := resolvePathsAndConfig()
	return WriteConfig(paths.ConfigPath(), Config{Enabled: false})
}

// defaultUser returns the current user in DOMAIN\\user form for the task.
func defaultUser() string {
	if u := os.Getenv("USERDOMAIN"); u != "" {
		if n := os.Getenv("USERNAME"); n != "" {
			return u + "\\" + n
		}
	}
	if n := os.Getenv("USERNAME"); n != "" {
		return n
	}
	return ""
}

// networkReachable is a lightweight reachability probe. It dials a well-known
// address without sending data; success means the network stack is up.
func networkReachable() (bool, error) {
	// Use a TCP dial to a public resolver; a short timeout keeps boot fast.
	return dialReachable("1.1.1.1:53", 2*time.Second)
}

// dialReachable dials addr with a timeout. It is a variable so tests can stub it.
var dialReachable = func(addr string, timeout time.Duration) (bool, error) {
	// Implemented in netprobe.go to keep this file portable.
	return probeDial(addr, timeout)
}

// ensure filepath is used (kept for future path helpers).
var _ = filepath.Join