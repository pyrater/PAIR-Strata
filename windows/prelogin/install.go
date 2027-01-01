// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const TaskName = "PAIR Strata Pre-login Worker"

type Runner interface {
	Run(name string, args ...string) (string, error)
}
type ExecRunner struct{}

func (ExecRunner) Run(name string, args ...string) (string, error) {
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("missing Windows system root")
	}
	out, err := exec.Command(filepath.Join(root, "System32", name), args...).CombinedOutput()
	return string(out), err
}

// RegisterTaskDefinition: TASK_CREATE (2), TASK_LOGON_S4U (2), LUA (0).
// Never replace another definition, elevate the action, or request a secret.
func Install(r Runner, exe string) error {
	if !filepath.IsAbs(exe) {
		return fmt.Errorf("absolute executable required")
	}
	script := `$ErrorActionPreference='Stop'
$s=New-Object -ComObject Schedule.Service
$s.Connect()
$id=[Security.Principal.WindowsIdentity]::GetCurrent()
if ($id.IsSystem -or $id.IsAnonymous -or $id.User.Value -in 'S-1-5-19','S-1-5-20' -or $id.User.Value.EndsWith('-500')) { throw 'Use the paired desktop account' }
$t=$s.NewTask(0)
$t.Principal.UserId=$id.User.Value
$t.Principal.LogonType=2
$t.Principal.RunLevel=0
$t.Settings.ExecutionTimeLimit='PT0S'
$null=$t.Triggers.Create(8)
$a=$t.Actions.Create(0)
$a.Path=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('` + base64.StdEncoding.EncodeToString([]byte(exe)) + `'))
$a.Arguments='run'
$null=$s.GetFolder('\').RegisterTaskDefinition('` + TaskName + `',$t,2,$id.User.Value,$null,2,$null)`
	_, err := r.Run(filepath.Join("WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	if err != nil {
		return fmt.Errorf("create-only registration failed; check task name and boot trigger permissions: %w", err)
	}
	return nil
}

func Uninstall(r Runner) error {
	_, err := r.Run("schtasks.exe", "/Delete", "/TN", TaskName, "/F")
	return err
}

type TaskStatus struct {
	Exists bool
	Raw    string
	Error  error
}

func Status(r Runner) (*TaskStatus, error) {
	out, err := r.Run("schtasks.exe", "/Query", "/TN", TaskName, "/FO", "LIST")
	return &TaskStatus{Exists: err == nil, Raw: out, Error: err}, err
}
