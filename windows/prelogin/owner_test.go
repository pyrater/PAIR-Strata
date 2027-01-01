// SPDX-License-Identifier: Apache-2.0
//
// owner_test exercises the single-owner lock: acquire, stale takeover, heartbeat,
// and release. The clock and PID probe are injected so the tests are deterministic.
package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func tempOwnerLock(t *testing.T) (*OwnerLock, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, OwnerFileName)
	lock := NewOwnerLock(path, 15*time.Second)
	t.Cleanup(lock.closeMarker)
	lock.SetClock(func() time.Time { return time.Unix(1700000000, 0) })
	lock.SetPIDAlive(func(pid int) bool { return pid == os.Getpid() })
	return lock, path
}

func TestOwnerAcquireAndRead(t *testing.T) {
	lock, _ := tempOwnerLock(t)
	if err := lock.Acquire("serving"); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	rec, live := lock.LiveOwner()
	if !live {
		t.Fatal("expected live owner")
	}
	if rec.PID != os.Getpid() {
		t.Fatalf("pid = %d, want %d", rec.PID, os.Getpid())
	}
	if rec.Phase != "serving" {
		t.Fatalf("phase = %q, want serving", rec.Phase)
	}
}

func TestOwnerRejectsSecondLiveOwner(t *testing.T) {
	lock, path := tempOwnerLock(t)
	// Seed a record held by a different, live process. The holder's PID must
	// differ from ours, otherwise Acquire correctly treats it as our own record.
	now := time.Unix(1700000000, 0).UnixMilli()
	rec := OwnerRecord{PID: os.Getpid() + 4242, Host: "other-host", Phase: "serving", StartedAt: now, HeartbeatAt: now}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
	other := NewOwnerLock(path, 15*time.Second)
	other.SetClock(lock.now)
	other.SetPIDAlive(func(pid int) bool { return true })
	err = other.Acquire("serving")
	if err == nil {
		t.Fatal("expected ErrOwned for second live owner")
	}
	if !errors.Is(err, ErrOwned) {
		t.Fatalf("expected ErrOwned, got %v", err)
	}
	// Staleness is not evidence of shutdown.
	other.SetClock(func() time.Time { return time.Unix(1700000000, 0).Add(30 * time.Second) })
	if err := other.Acquire("serving"); !errors.Is(err, ErrOwned) {
		t.Fatalf("stale heartbeat bypassed lock: %v", err)
	}
}

func TestOwner_StaleRecordBlocksTakeover(t *testing.T) {
	lock, path := tempOwnerLock(t)
	if err := lock.Acquire("serving"); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	// Advance the clock past the TTL and mark the holder dead.
	lock.SetClock(func() time.Time { return time.Unix(1700000000, 0).Add(30 * time.Second) })
	lock.SetPIDAlive(func(pid int) bool { return false })
	rec, live := lock.LiveOwner()
	if live {
		t.Fatal("expected stale owner to be dead")
	}
	if rec != nil {
		t.Fatalf("expected nil record for stale owner, got %+v", rec)
	}
	// A stale heartbeat cannot rule out a surviving broker.
	other := NewOwnerLock(path, 15*time.Second)
	other.SetClock(func() time.Time { return time.Unix(1700000000, 0).Add(30 * time.Second) })
	other.SetPIDAlive(func(pid int) bool { return true })
	if err := other.Acquire("serving"); !errors.Is(err, ErrOwned) {
		t.Fatalf("takeover: %v", err)
	}
}

func TestOwnerHeartbeatRefreshes(t *testing.T) {
	lock, _ := tempOwnerLock(t)
	if err := lock.Acquire("serving"); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	lock.SetClock(func() time.Time { return time.Unix(1700000000, 0).Add(5 * time.Second) })
	if err := lock.Heartbeat("paused"); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	rec, _ := lock.Read()
	if rec.Phase != "paused" {
		t.Fatalf("phase = %q, want paused", rec.Phase)
	}
	if rec.HeartbeatAt != time.Unix(1700000000, 0).Add(5*time.Second).UnixMilli() {
		t.Fatalf("heartbeat not refreshed: %d", rec.HeartbeatAt)
	}
}

func TestOwnerRelease(t *testing.T) {
	lock, path := tempOwnerLock(t)
	if err := lock.Acquire("serving"); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("release: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("expected owner file removed")
	}
	// Releasing a missing file is not an error.
	if err := lock.Release(); err != nil {
		t.Fatalf("release missing: %v", err)
	}
}
