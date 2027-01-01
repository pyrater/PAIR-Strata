// SPDX-License-Identifier: Apache-2.0
//
// owner is the single-owner lock. The pre-login worker holds it while it is the
// one process serving PAIR before login; the desktop reads it to decide when it
// is safe to take over the broker/engine. Exactly one live owner exists at a
// time. Heartbeats are diagnostic only: a long drain can look stale.
//
// The record carries no secrets — only the holder's PID, host, phase and
// timestamps — so the desktop can render status without touching credentials.
package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// OwnerRecord is the persisted ownership state.
type OwnerRecord struct {
	Generation string `json:"generation"`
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
	generation string
	marker     *os.File
	path       string
	ttl        time.Duration
	now        func() time.Time
	// pidAlive reports whether a PID is running. It is optional; when nil the
	// probe is diagnostic only. Neither age nor PID permits takeover.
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

// IsStale reports heartbeat age only. It never permits takeover.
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

// Exclusive creation, not heartbeat age, arbitrates simultaneous starts.
func (o *OwnerLock) Acquire(phase string) error {
	if err := os.MkdirAll(filepath.Dir(o.path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(o.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return ErrOwned
	}
	if err != nil {
		return err
	}
	now := o.now()
	target := OwnerRecord{
		Generation:  rand.Text(),
		PID:         os.Getpid(),
		Host:        hostname(),
		Phase:       phase,
		StartedAt:   now.UnixMilli(),
		HeartbeatAt: now.UnixMilli(),
	}
	if err = json.NewEncoder(f).Encode(target); err != nil {
		return errors.Join(err, f.Close())
	}
	// Windows opens without FILE_SHARE_DELETE. Keep this exact file pinned
	// across readiness probes, lease changes, drain and shutdown.
	o.marker = f
	o.generation = target.Generation
	return nil
}

func (o *OwnerLock) closeMarker() {
	if o.marker != nil {
		_ = o.marker.Close()
		o.marker = nil
	}
}

func (o *OwnerLock) check() error {
	r, err := o.Read()
	if err != nil {
		return err
	}
	if r == nil || o.marker == nil || o.generation == "" || r.Generation != o.generation || r.PID != os.Getpid() {
		return fmt.Errorf("ownership lost: %w", ErrOwned)
	}
	return nil
}

// Heartbeat refreshes the holder's timestamp and phase. It is a no-op error when
// the record was taken over by someone else, so the caller can detect loss.
func (o *OwnerLock) Heartbeat(phase string) error {
	rec, err := o.Read()
	if err != nil {
		return err
	}
	if rec == nil || o.marker == nil || rec.Generation != o.generation || rec.PID != os.Getpid() {
		return fmt.Errorf("ownership lost: %w", ErrOwned)
	}
	rec.Phase = phase
	rec.HeartbeatAt = o.now().UnixMilli()
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if _, err = o.marker.WriteAt(data, 0); err != nil {
		return err
	}
	return o.marker.Truncate(int64(len(data)))
}

// Release removes the record. Missing file is not an error.
func (o *OwnerLock) Release() error {
	if o.marker == nil && o.generation == "" {
		return nil
	}
	if err := o.check(); err != nil {
		o.closeMarker()
		return err
	}
	o.closeMarker()
	// Recheck after dropping the Windows delete guard. A valid successor
	// cannot acquire until this generation's marker has been removed.
	r, err := o.Read()
	if err != nil {
		return err
	}
	if r == nil || r.Generation != o.generation {
		return ErrOwned
	}
	o.generation = ""
	err = os.Remove(o.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("release owner: %w", err)
	}
	return nil
}
