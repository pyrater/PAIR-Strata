// SPDX-License-Identifier: Apache-2.0
//
// install manages the pre-login worker's service lifecycle through the Windows
// Task Scheduler. The worker is registered as a scheduled task that starts at
// boot (ONSTART) and runs as the configured user "whether the user is logged on
// or not," so the PAIR backend can serve before any interactive session exists.
//
// Design constraints honoured here:
//   - No elevated user-controlled binaries: the task runs as the user with
//     limited privileges (/RL LIMITED), not as an elevated admin token.
//   - No plaintext passwords in config: the task credential lives in the Task
//     Scheduler's LSA secret, never in prelogin.json or the owner record. The
//     password is passed to schtasks once, transiently, and is not persisted by
//     the worker.
//   - Rollback: the previous task definition is exported to XML before the new
//     task is written, and restored if creation fails.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// TaskName is the scheduled task's registered name.
const TaskName = "PAIR Strata Pre-login Worker"

// Runner executes a command and returns its combined output. It is an interface
// so the installer is testable without a real schtasks.
type Runner interface {
	Run(name string, args ...string) (string, error)
}

// ExecRunner runs commands via os/exec.
type ExecRunner struct{}

// Run executes name with args and returns stdout+stderr.
func (ExecRunner) Run(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

// InstallOptions configures the task installation.
type InstallOptions struct {
	// User is the account the task runs as (e.g. "DOMAIN\\user" or a local name).
	User string
	// Password is the account password, passed transiently to schtasks. It is not
	// written to any config file by the worker.
	Password string
	// ExePath is the absolute path to pair-prelogin.exe.
	ExePath string
	// BackupDir is where the previous task XML is stored for rollback. Defaults
	// to the user-data directory.
	BackupDir string
}

// Install registers (or replaces) the pre-login scheduled task. It exports the
// existing task definition for rollback, creates the new task, and restores the
// backup if creation fails.
func Install(runner Runner, opts InstallOptions) error {
	if opts.ExePath == "" {
		return fmt.Errorf("install: executable path required")
	}
	if opts.User == "" {
		return fmt.Errorf("install: run-as user required")
	}
	// Rollback point: export the current task definition, if any.
	backup := ""
	if opts.BackupDir != "" {
		xml, err := runner.Run("schtasks", "/Query", "/TN", TaskName, "/XML")
		if err == nil && strings.TrimSpace(xml) != "" {
			backup = xml
			backupPath := filepath.Join(opts.BackupDir, TaskName+".bak.xml")
			if err := os.WriteFile(backupPath, []byte(xml), 0o644); err != nil {
				return fmt.Errorf("install: write backup: %w", err)
			}
		}
	}

	action := fmt.Sprintf("%s run", QuoteIfSpace(opts.ExePath))
	args := []string{
		"/Create", "/TN", TaskName,
		"/TR", action,
		"/SC", "ONSTART",
		"/RU", opts.User,
		"/RL", "LIMITED",
		"/F",
	}
	if opts.Password != "" {
		args = append(args, "/RP", opts.Password)
	}
	if _, err := runner.Run("schtasks", args...); err != nil {
		// Rollback: restore the previous definition if we have one.
		if backup != "" {
			restoreArgs := []string{"/Create", "/TN", TaskName, "/XML", backup, "/F"}
			if _, rerr := runner.Run("schtasks", restoreArgs...); rerr != nil {
				return fmt.Errorf("install: %w (rollback also failed: %v)", err, rerr)
			}
		}
		return fmt.Errorf("install: %w", err)
	}
	return nil
}

// Uninstall removes the scheduled task.
func Uninstall(runner Runner) error {
	if _, err := runner.Run("schtasks", "/Delete", "/TN", TaskName, "/F"); err != nil {
		return fmt.Errorf("uninstall: %w", err)
	}
	return nil
}

// TaskStatus is the queried state of the scheduled task.
type TaskStatus struct {
	// Exists reports whether the task is registered.
	Exists bool
	// Raw is the raw schtasks query output.
	Raw string
	// Error is any query error (nil when the task exists or is simply absent).
	Error error
}

// Status queries the scheduled task's registration state.
func Status(runner Runner) (*TaskStatus, error) {
	out, err := runner.Run("schtasks", "/Query", "/TN", TaskName, "/FO", "LIST")
	if err != nil {
		// A non-zero exit with "not found" text means the task is absent.
		if strings.Contains(strings.ToLower(out), "not found") || strings.Contains(strings.ToLower(out), "не найден") {
			return &TaskStatus{Exists: false, Raw: out}, nil
		}
		return &TaskStatus{Exists: false, Raw: out, Error: err}, nil
	}
	return &TaskStatus{Exists: true, Raw: out}, nil
}

// QuoteIfSpace wraps a path in quotes when it contains spaces, so the task action
// is parsed correctly by the Task Scheduler.
func QuoteIfSpace(path string) string {
	if strings.Contains(path, " ") && !strings.HasPrefix(path, "\"") {
		return "\"" + path + "\""
	}
	return path
}