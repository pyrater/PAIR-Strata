// SPDX-License-Identifier: Apache-2.0
//
// install_test exercises the scheduled-task lifecycle with a fake runner: install
// builds the right schtasks arguments, rollback restores the previous definition,
// uninstall deletes, and status reports existence.
package main

import (
	"strings"
	"testing"
)

// fakeRunner records commands and returns canned output.
type fakeRunner struct {
	calls   [][]string
	outputs map[string]string
	failOn  string
}

func (r *fakeRunner) Run(name string, args ...string) (string, error) {
	r.calls = append(r.calls, append([]string{name}, args...))
	key := name + " " + strings.Join(args, " ")
	if r.failOn != "" && strings.Contains(key, r.failOn) {
		return r.outputs[key], &fakeErr{msg: "schtasks failed"}
	}
	return r.outputs[key], nil
}

type fakeErr struct{ msg string }

func (e *fakeErr) Error() string { return e.msg }

func TestInstallBuildsSchtasksArgs(t *testing.T) {
	r := &fakeRunner{outputs: map[string]string{}}
	err := Install(r, InstallOptions{
		User:      "DESKTOP\\joe",
		Password:  "secret",
		ExePath:   `C:\Program Files\PAIR\pair-prelogin.exe`,
		BackupDir: "",
	})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if len(r.calls) != 1 {
		t.Fatalf("expected 1 schtasks call, got %d", len(r.calls))
	}
	args := r.calls[0]
	joined := strings.Join(args, " ")
	for _, want := range []string{"/Create", "/TN", TaskName, "/SC", "ONSTART", "/RU", "DESKTOP\\joe", "/RL", "LIMITED", "/RP", "secret", "/F"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %q", want, joined)
		}
	}
	// The action quotes the path because it contains spaces.
	if !strings.Contains(joined, `"C:\Program Files\PAIR\pair-prelogin.exe" run`) {
		t.Fatalf("expected quoted action, got %q", joined)
	}
}

func TestInstallRollbackRestoresPrevious(t *testing.T) {
	r := &fakeRunner{
		outputs: map[string]string{
			"schtasks /Query /TN " + TaskName + " /XML": "<Task>previous</Task>",
		},
		failOn: "/Create /TN " + TaskName + " /TR",
	}
	err := Install(r, InstallOptions{
		User:      "DESKTOP\\joe",
		ExePath:   `C:\PAIR\pair-prelogin.exe`,
		BackupDir: t.TempDir(),
	})
	if err == nil {
		t.Fatal("expected install to fail")
	}
	// A rollback /Create with /XML must have been attempted.
	var sawRollback bool
	for _, call := range r.calls {
		joined := strings.Join(call, " ")
		if strings.Contains(joined, "/XML") && strings.Contains(joined, "<Task>previous</Task>") {
			sawRollback = true
		}
	}
	if !sawRollback {
		t.Fatalf("expected rollback restore, calls: %v", r.calls)
	}
}

func TestUninstallDeletes(t *testing.T) {
	r := &fakeRunner{outputs: map[string]string{}}
	if err := Uninstall(r); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	joined := strings.Join(r.calls[0], " ")
	if !strings.Contains(joined, "/Delete") || !strings.Contains(joined, TaskName) {
		t.Fatalf("expected delete of %q, got %q", TaskName, joined)
	}
}

func TestStatusReportsMissing(t *testing.T) {
	r := &fakeRunner{outputs: map[string]string{}}
	r.failOn = "/Query"
	st, err := Status(r)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if st.Exists {
		t.Fatal("expected task absent")
	}
}

func TestStatusReportsPresent(t *testing.T) {
	r := &fakeRunner{outputs: map[string]string{
		"schtasks /Query /TN " + TaskName + " /FO LIST": "TaskName: " + TaskName,
	}}
	st, err := Status(r)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !st.Exists {
		t.Fatal("expected task present")
	}
}

func TestQuoteIfSpace(t *testing.T) {
	if got := QuoteIfSpace(`C:\PAIR\app.exe`); got != `C:\PAIR\app.exe` {
		t.Fatalf("unexpected: %q", got)
	}
	if got := QuoteIfSpace(`C:\Program Files\app.exe`); got != `"C:\Program Files\app.exe"` {
		t.Fatalf("unexpected: %q", got)
	}
}