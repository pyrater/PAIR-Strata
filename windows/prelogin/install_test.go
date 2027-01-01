// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRunner struct {
	calls []string
	err   error
}

func (r *fakeRunner) Run(name string, args ...string) (string, error) {
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	return "", r.err
}
func TestInstall_OnlyCreatesLimitedCurrentUserTask(t *testing.T) {
	if cmdInstall([]string{"unexpected"}) == nil {
		t.Fatal("accepted arguments")
	}
	for _, failure := range []error{nil, errors.New("already exists")} {
		r := &fakeRunner{err: failure}
		exe := filepath.Join(t.TempDir(), "PAIR user's app.exe")
		err := Install(r, exe)
		if !errors.Is(err, failure) || len(r.calls) != 1 {
			t.Fatalf("%v %v", err, r.calls)
		}
		for _, want := range []string{"-NoProfile -NonInteractive", "WindowsIdentity]::GetCurrent()", ".RunLevel=0", ".LogonType=2", "Triggers.Create(8)", base64.StdEncoding.EncodeToString([]byte(exe)), ".Arguments='run'", "RegisterTaskDefinition('" + TaskName + "',$t,2,$id.User.Value,$null,2,$null)"} {
			if !strings.Contains(r.calls[0], want) {
				t.Fatal(want)
			}
		}
	}
}
func TestStatusAndUninstall(t *testing.T) {
	r := new(fakeRunner)
	s, err := Status(r)
	if err != nil || !s.Exists || !strings.Contains(r.calls[0], "/Query /TN "+TaskName) {
		t.Fatal(r)
	}
	if Uninstall(r) != nil || !strings.Contains(r.calls[1], "/Delete /TN "+TaskName) {
		t.Fatal(r)
	}
	r.err = errors.New("query failed")
	if s, err := Status(r); err == nil || s.Exists {
		t.Fatal("invalid status")
	}
}
