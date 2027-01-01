// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type loggingPolicy struct {
	Level         string `json:"level"`
	RetentionDays int    `json:"retentionDays"`
	Locked        bool   `json:"locked"`
	invalid       bool
	epoch         uint64
}

func (p loggingPolicy) history() bool { return p.Level != "off" && p.Level != "basic" }
func currentPolicy() loggingPolicy {
	if !explorerOn() {
		return loggingPolicy{Level: "off", Locked: true}
	}
	if p := explorer.policy.Load(); p != nil {
		return *p
	}
	return loggingPolicy{Level: "detailed"}
}

// A request cannot acquire more logging privileges while streaming.
type loggingKey struct{}

func requestPolicy(ctx context.Context) loggingPolicy {
	p := currentPolicy()
	if ctx != nil {
		if start, ok := ctx.Value(loggingKey{}).(loggingPolicy); ok && (start.Level != p.Level || start.epoch != p.epoch) {
			return loggingPolicy{Level: "off"}
		}
	}
	return p
}

func settingsPath() string { return filepath.Join(explorerDir(), "settings.json") }
func decodePolicy(in io.Reader) (loggingPolicy, error) {
	var v struct {
		Level         string
		RetentionDays *int
		ConfirmFull   bool
	}
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if dec.Decode(&v) != nil || dec.Decode(new(any)) != io.EOF || v.RetentionDays == nil || *v.RetentionDays < 0 || *v.RetentionDays > 106751 {
		return loggingPolicy{}, unavailable
	}
	switch v.Level {
	case "basic", "off", "detailed", "debug":
	case "full":
		if !v.ConfirmFull {
			return loggingPolicy{}, unavailable
		}
	default:
		return loggingPolicy{}, unavailable
	}
	return loggingPolicy{Level: v.Level, RetentionDays: *v.RetentionDays}, nil
}

// Read just the policy synchronously before accepting traffic. The potentially
// large record index remains on the background writer. Never guess consent.
func (s *explorerStore) initPolicy() {
	s.policyOnce.Do(func() {
		p := loggingPolicy{Level: "off", invalid: true}
		defer func() { s.policy.Store(&p) }()
		if !explorerOn() || os.MkdirAll(explorerDir(), 0700) != nil || !privatePath(explorerDir(), true) {
			return
		}
		path := settingsPath()
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			p = loggingPolicy{Level: "detailed"}
			return
		}
		if !privatePath(path, false) {
			return
		}
		f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return
		}
		defer f.Close()
		if st, e := f.Stat(); e != nil || st.Size() > 4096 {
			return
		}
		if v, e := decodePolicy(io.LimitReader(f, 4097)); e == nil {
			p = v
		}
	})
}

func (s *explorerStore) savePolicy(p loggingPolicy) error {
	s.writer.Lock()
	defer s.writer.Unlock()
	if !ready() || currentPolicy().invalid {
		return unavailable
	}
	path := settingsPath()
	if _, err := os.Lstat(path); !os.IsNotExist(err) && !privatePath(path, false) {
		return unavailable
	}
	f, err := os.CreateTemp(explorerDir(), ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if json.NewEncoder(f).Encode(map[string]any{"level": p.Level, "retentionDays": p.RetentionDays, "confirmFull": p.Level == "full"}) != nil || f.Sync() != nil || f.Close() != nil || os.Rename(f.Name(), path) != nil {
		return unavailable
	}
	prev := currentPolicy()
	p.epoch = prev.epoch
	if p.Level != prev.Level {
		p.epoch++ // revoke in-flight and queued captures, even across off -> full
	}
	s.policy.Store(&p)
	s.expireHistory()
	return nil
}

func explorerSettings(w http.ResponseWriter, r *http.Request) {
	p := currentPolicy()
	if p.Locked && r.Method == http.MethodPost {
		apiError(w, 403, "Explorer locked")
		return
	}
	if !p.Locked && (!ready() || p.invalid) {
		apiError(w, 503, "Settings unavailable")
		return
	}
	if r.Method == http.MethodPost {
		v, e := decodePolicy(http.MaxBytesReader(w, r.Body, 4096))
		if e != nil {
			apiError(w, 400, "Invalid settings or missing full consent")
			return
		}
		if explorer.savePolicy(v) != nil {
			apiError(w, 503, "Settings unavailable")
			return
		}
		p = v
	}
	jsonResponse(w, 200, p)
}

// Caller holds writer. Only valid, indexed private exchanges are eligible.
func (s *explorerStore) expireHistory() {
	days := currentPolicy().RetentionDays
	if days == 0 || !privatePath(explorerDir(), true) {
		return
	}
	cutoff := time.Now().Unix() - int64(days)*86400
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, r := range s.index {
		if r.At <= 0 || r.At >= cutoff {
			continue
		}
		path := filepath.Join(explorerDir(), id+".pair")
		if !privatePath(path, false) || os.Remove(path) != nil {
			s.health.WriteFailures++
			continue
		}
		delete(s.index, id)
		s.health.Disk -= r.size
		if r.Incomplete {
			s.health.Incomplete--
		}
	}
}
