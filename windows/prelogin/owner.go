// SPDX-License-Identifier: Apache-2.0
//
// owner is the single-owner lock. The pre-login worker holds it while it is the
// one process serving PAIR before login; the desktop reads it to decide when it
// is safe to take over the broker/engine. Exactly one live owner exists at a
// time: a fresh heartbeat means the holder is alive, a stale heartbeat means the
// holder died and its lock can be taken over.
//
// The record carries no secrets — only the holder's PID, host, phase and
// timestamps — so the desktop can render status without touching credentials.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// OwnerRecord is the persisted ownership state.
type OwnerRecord struct {
	// PID is the owning process id.
	PID int `json:"pid"`
	// Host is the owning machine's hostname.
	Host string `json:"host"`
	// Phase is the worker's current phase (waiting-network, serving, paused,
	// draining, ...). Informational only.
	Phase string `json:"phase"`
	// StartedAt is the unix-millisecond the ownership was first acquired.
	StartedAt int64 `json:"startedAt"`
	// HeartbeatAt is the unix-millisecond of the most recent heartbeat.
	HeartbeatAt int64 `json:"heartbeatAt"`
}

// ErrOwned reports that another live process already holds the lock.
var ErrOwned = errors.New("pre-login owner already held")

// OwnerLock reads and writes the owner record with an injectable clock so tests
// are deterministic.
type OwnerLock struct {
	path string
	ttl  time.Duration
	now  func() time.Time
	// pidAlive reports whether a PID is running. It is optional; when nil the
	// lock relies on the heartbeat TTL alone.
	pidAlive func(pid int) bool
}

// NewOwnerLock builds a lock for path with the given staleness TTL.
func NewOwnerLock(path string, ttl time.Duration) *OwnerLock {
	return &OwnerLock{path: path, ttl: ttl, now: time.Now}
}

// SetClock overrides the clock (tests).
func (o *OwnerLock) SetClock(now func() time.Time) { o.now = now }

// SetPIDAlive overrides the liveness probe (tests).
func (o *OwnerLock) SetPIDAlive(fn func(pid int) bool) { o.pidAlive = fn }

// Read returns the current record, or nil when the file is absent.
func (o *OwnerLock) Read() (*OwnerRecord, error) {
	data, err := os.ReadFile(o.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read owner: %w", err)
	}
	var rec OwnerRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("parse owner: %w", err)
	}
	return &rec, nil
}

// IsStale reports whether a record's heartbeat is older than the TTL, meaning the
// holder is presumed dead and the lock can be taken over.
func (o *OwnerLock) IsStale(rec *OwnerRecord) bool {
	if rec == nil {
		return true
	}
	age := o.now().Sub(time.UnixMilli(rec.HeartbeatAt))
	return age > o.ttl
}

// LiveOwner returns the current record when it is held by a live process: a fresh
// heartbeat AND (when a probe is configured) a running PID.
func (o *OwnerLock) LiveOwner() (*OwnerRecord, bool) {
	rec, err := o.Read()
	if err != nil || rec == nil {
		return nil, false
	}
	if o.IsStale(rec) {
		return nil, false
	}
	if o.pidAlive != nil && !o.pidAlive(rec.PID) {
		return nil, false
	}
	return rec, true
}

// Acquire takes ownership. It fails with ErrOwned when another live process holds
// the lock; a stale record is taken over. The record is written atomically.
func (o *OwnerLock) Acquire(phase string) error {
	rec, live := o.LiveOwner()
	if live && rec.PID != os.Getpid() {
		return fmt.Errorf("%w by pid %d on %s", ErrOwned, rec.PID, rec.Host)
	}
	now := o.now()
	target := OwnerRecord{
		PID:         os.Getpid(),
		Host:        hostname(),
		Phase:       phase,
		StartedAt:   now.UnixMilli(),
		HeartbeatAt: now.UnixMilli(),
	}
	// Preserve the original start time when taking over our own stale record.
	if rec != nil && rec.PID == os.Getpid() {
		target.StartedAt = rec.StartedAt
	}
	return o.write(target)
}

// Heartbeat refreshes the holder's timestamp and phase. It is a no-op error when
// the record was taken over by someone else, so the caller can detect loss.
func (o *OwnerLock) Heartbeat(phase string) error {
	rec, err := o.Read()
	if err != nil {
		return err
	}
	if rec == nil || rec.PID != os.Getpid() {
		return fmt.Errorf("ownership lost: %w", ErrOwned)
	}
	rec.Phase = phase
	rec.HeartbeatAt = o.now().UnixMilli()
	return o.write(*rec)
}

// Release removes the record. Missing file is not an error.
func (o *OwnerLock) Release() error {
	err := os.Remove(o.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("release owner: %w", err)
	}
	return nil
}

func (o *OwnerLock) write(rec OwnerRecord) error {
	if err := os.MkdirAll(filepath.Dir(o.path), 0o755); err != nil {
		return fmt.Errorf("create owner directory: %w", err)
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return fmt.Errorf("encode owner: %w", err)
	}
	data = append(data, '\n')
	tmp := o.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write owner: %w", err)
	}
	if err := os.Rename(tmp, o.path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("commit owner: %w", err)
	}
	return nil
}