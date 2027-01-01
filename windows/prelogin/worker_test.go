// SPDX-License-Identifier: Apache-2.0
//
// worker_test exercises the state machine with injected fakes: handoff, session
// uncertainty, manual-off, idle pause/resume, and the full Run lifecycle.
package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeBroker records the actions the worker takes against it.
type fakeBroker struct {
	ready    bool
	started  bool
	stopped  bool
	paused   int
	resumed  int
	drained  bool
	engines  []EngineStatus
	failStop error
}

func (b *fakeBroker) Start(ctx context.Context) error { b.started = true; b.ready = true; return nil }
func (b *fakeBroker) Stop(ctx context.Context) error {
	b.stopped = true
	b.ready = false
	return b.failStop
}
func (b *fakeBroker) Ready() bool { return b.ready }
func (b *fakeBroker) Installed(ctx context.Context) ([]EngineStatus, error) {
	return b.engines, nil
}
func (b *fakeBroker) PauseAll(ctx context.Context) error  { b.paused++; return nil }
func (b *fakeBroker) ResumeAll(ctx context.Context) error { b.resumed++; return nil }
func (b *fakeBroker) Drain(ctx context.Context) error     { b.drained = true; return nil }

// fakeIcarus records announcements.
type fakeIcarus struct {
	announces []string
	active    int
}

func (i *fakeIcarus) Announce(state, why, telemetry string) (*Ack, error) {
	i.announces = append(i.announces, state+"/"+why)
	active := i.active
	if active > 0 {
		i.active--
	}
	return &Ack{Protocol: IcarusProtocol, Active: active, Blocked: state != "ready"}, nil
}

// fakeSession returns a fixed state.
type fakeSession struct {
	state SessionState
	err   error
}

func (s *fakeSession) State() (SessionState, error) { return s.state, s.err }

// fakeNet reports a fixed reachability.
type fakeNet struct{ reachable bool }

func (n *fakeNet) Reachable() (bool, error) { return n.reachable, nil }

// fakeIdle returns a fixed action.
type fakeIdle struct{ action IdleAction }

func (f *fakeIdle) Evaluate(ctx context.Context) (IdleAction, error) { return f.action, nil }

// newTestWorker builds a worker with fakes and a temp user-data directory.
func newTestWorker(t *testing.T, session SessionSource, idle *IdleGuard) (*Worker, *Paths) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	paths := &Paths{
		UserData:    dir,
		Cluster:     filepath.Join(dir, "cluster"),
		Resources:   dir,
		ownerFile:   filepath.Join(dir, OwnerFileName),
		configFile:  filepath.Join(dir, ConfigFileName),
		commandFile: filepath.Join(dir, CommandFileName),
		handoffFile: filepath.Join(dir, HandoffFileName),
		idleFile:    filepath.Join(dir, IdleConfigFileName),
	}
	owner := NewOwnerLock(paths.OwnerPath(), 15*time.Second)
	owner.SetClock(func() time.Time { return time.Unix(1700000000, 0) })
	owner.SetPIDAlive(func(pid int) bool { return pid == os.Getpid() })
	w := NewWorker(WorkerDeps{
		Paths:    paths,
		Owner:    owner,
		Broker:   &fakeBroker{},
		Icarus:   &fakeIcarus{},
		Session:  session,
		Net:      &fakeNet{reachable: true},
		Idle:     idle,
		Clock:    func() time.Time { return time.Unix(1700000000, 0) },
		Sleep:    func(time.Duration) {},
		Log:      func(string, ...any) {},
		Interval: time.Millisecond,
	})
	return w, paths
}

func writeConfig(t *testing.T, paths *Paths, enabled bool) {
	t.Helper()
	if err := WriteConfig(paths.ConfigPath(), Config{Enabled: enabled}); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

func TestStepHandoffRequest(t *testing.T) {
	w, paths := newTestWorker(t, &fakeSession{state: SessionNone}, nil)
	writeConfig(t, paths, true)
	req := HandoffRequest{RequestedAt: time.Now().UnixMilli(), Reason: "desktop-starting"}
	data, _ := json.Marshal(req)
	if err := os.WriteFile(paths.HandoffPath(), data, 0o644); err != nil {
		t.Fatalf("write handoff: %v", err)
	}
	action, err := w.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if action != ActionHandoff {
		t.Fatalf("action = %d, want ActionHandoff", action)
	}
	// The handoff file is consumed.
	if _, err := os.Stat(paths.HandoffPath()); !os.IsNotExist(err) {
		t.Fatal("expected handoff file consumed")
	}
}

func TestStepSessionActiveHandsOff(t *testing.T) {
	w, paths := newTestWorker(t, &fakeSession{state: SessionActive}, nil)
	writeConfig(t, paths, true)
	action, err := w.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if action != ActionHandoff {
		t.Fatalf("action = %d, want ActionHandoff", action)
	}
}

func TestStepSessionUnknownPauses(t *testing.T) {
	w, paths := newTestWorker(t, &fakeSession{state: SessionUnknown}, nil)
	writeConfig(t, paths, true)
	action, err := w.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if action != ActionPause {
		t.Fatalf("action = %d, want ActionPause", action)
	}
}

func TestStepSessionErrorPauses(t *testing.T) {
	w, paths := newTestWorker(t, &fakeSession{state: SessionUnknown, err: errTest}, nil)
	writeConfig(t, paths, true)
	action, err := w.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if action != ActionPause {
		t.Fatalf("action = %d, want ActionPause", action)
	}
}

func TestStepManualOffCommand(t *testing.T) {
	w, paths := newTestWorker(t, &fakeSession{state: SessionNone}, nil)
	writeConfig(t, paths, true)
	cmd := Command{Command: "off", At: time.Now().UnixMilli()}
	data, _ := json.Marshal(cmd)
	if err := os.WriteFile(paths.CommandPath(), data, 0o644); err != nil {
		t.Fatalf("write command: %v", err)
	}
	action, err := w.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if action != ActionStop {
		t.Fatalf("action = %d, want ActionStop", action)
	}
	if !w.manualOff {
		t.Fatal("expected manualOff set")
	}
}

func TestStepConfigDisabledStops(t *testing.T) {
	w, paths := newTestWorker(t, &fakeSession{state: SessionNone}, nil)
	writeConfig(t, paths, false)
	action, err := w.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if action != ActionStop {
		t.Fatalf("action = %d, want ActionStop", action)
	}
}

func TestStepIdlePauseAndResume(t *testing.T) {
	// Idle pause.
	w, paths := newTestWorker(t, &fakeSession{state: SessionNone}, &IdleGuard{cfg: IdleConfig{GPU: true}, highSamples: 2, now: func() time.Time { return time.Unix(1700000000, 0) }})
	writeConfig(t, paths, true)
	action, err := w.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if action != ActionPause {
		t.Fatalf("idle pause: action = %d, want ActionPause", action)
	}

	// Idle resume: not busy, lastBusy old enough.
	w2, paths2 := newTestWorker(t, &fakeSession{state: SessionNone}, &IdleGuard{
		cfg:      IdleConfig{GPU: true, Minutes: 5},
		lastBusy: time.Unix(1700000000, 0).Add(-10 * time.Minute),
		now:      func() time.Time { return time.Unix(1700000000, 0) },
	})
	writeConfig(t, paths2, true)
	action, err = w2.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if action != ActionResume {
		t.Fatalf("idle resume: action = %d, want ActionResume", action)
	}
}

func TestStepNoneWhenIdle(t *testing.T) {
	w, paths := newTestWorker(t, &fakeSession{state: SessionNone}, &IdleGuard{cfg: IdleConfig{GPU: true}, now: func() time.Time { return time.Unix(1700000000, 0) }})
	writeConfig(t, paths, true)
	action, err := w.Step(context.Background())
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if action != ActionNone {
		t.Fatalf("action = %d, want ActionNone", action)
	}
}

func TestRunHandoffReleasesOwnership(t *testing.T) {
	w, paths := newTestWorker(t, &fakeSession{state: SessionNone}, nil)
	link := w.icarus.(*fakeIcarus)
	link.active = 1
	writeConfig(t, paths, true)
	// Request handoff before Run starts serving.
	req := HandoffRequest{RequestedAt: time.Now().UnixMilli()}
	data, _ := json.Marshal(req)
	if err := os.WriteFile(paths.HandoffPath(), data, 0o644); err != nil {
		t.Fatalf("write handoff: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := w.Run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}
	// Ownership released.
	if _, live := w.owner.LiveOwner(); live {
		t.Fatal("expected ownership released after handoff")
	}
	// Broker drained and stopped.
	if len(link.announces) != 2 || link.announces[0] != "draining/pc" || link.announces[1] != "draining/pc" {
		t.Fatal(link.announces)
	}
	broker := w.broker.(*fakeBroker)
	if !broker.drained {
		t.Fatal("expected broker drained")
	}
	if !broker.stopped {
		t.Fatal("expected broker stopped")
	}
}

func TestRun_FailedStopRetainsMarker(t *testing.T) {
	w, p := newTestWorker(t, &fakeSession{state: SessionNone}, nil)
	writeConfig(t, p, true)
	w.broker.(*fakeBroker).failStop = errTest
	if err := os.WriteFile(p.HandoffPath(), []byte(`{"requestedAt":1700000000000}`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if w.Run(ctx) == nil {
		t.Fatal("stop failure suppressed")
	}
	if _, err := os.Stat(p.OwnerPath()); err != nil {
		t.Fatal("released before exit", err)
	}
}

func TestRunDisabledNoOp(t *testing.T) {
	w, paths := newTestWorker(t, &fakeSession{state: SessionNone}, nil)
	writeConfig(t, paths, false)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := w.Run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}
	// No ownership acquired.
	if _, live := w.owner.LiveOwner(); live {
		t.Fatal("expected no ownership when disabled")
	}
}

var errTest = errTestErr{}

type errTestErr struct{}

func (errTestErr) Error() string { return "session probe failed" }
