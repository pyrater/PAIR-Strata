// SPDX-License-Identifier: Apache-2.0
//
// idle_test exercises the GPU/VRAM auto-pause policy with an injected sampler and
// clock: GPU threshold, VRAM threshold, manual pause, and idle resume.
package main

import (
	"context"
	"testing"
	"time"
)

// staticSampler returns a fixed sample.
type staticSampler struct{ sample GPUSample }

func (s *staticSampler) Sample() (GPUSample, error) { return s.sample, nil }

func TestIdleNoProtectionWhenDisabled(t *testing.T) {
	g := NewIdleGuard(IdleConfig{GPU: false, VRAM: false, Manual: false}, &staticSampler{GPUSample{GPU: 90, MiB: 900}})
	action, err := g.Evaluate(context.Background())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if action != IdleNone {
		t.Fatalf("action = %d, want IdleNone", action)
	}
}

func TestIdleGPUSamplePauses(t *testing.T) {
	g := NewIdleGuard(IdleConfig{GPU: true, Limit: 10}, &staticSampler{GPUSample{GPU: 50, MiB: -1}})
	// First high sample does not pause (needs two consecutive).
	action, _ := g.Evaluate(context.Background())
	if action != IdleNone {
		t.Fatalf("first sample: action = %d, want IdleNone", action)
	}
	// Second consecutive high sample pauses.
	action, _ = g.Evaluate(context.Background())
	if action != IdlePause {
		t.Fatalf("second sample: action = %d, want IdlePause", action)
	}
}

func TestIdleVRAMPausesImmediately(t *testing.T) {
	g := NewIdleGuard(IdleConfig{GPU: true, VRAM: true, Limit: 10, MiB: 256}, &staticSampler{GPUSample{GPU: 0, MiB: 500}})
	action, _ := g.Evaluate(context.Background())
	if action != IdlePause {
		t.Fatalf("action = %d, want IdlePause", action)
	}
}

func TestIdleManualPauseHolds(t *testing.T) {
	g := NewIdleGuard(IdleConfig{GPU: true, Manual: true}, &staticSampler{GPUSample{GPU: 0, MiB: 0}})
	action, _ := g.Evaluate(context.Background())
	if action != IdlePause {
		t.Fatalf("action = %d, want IdlePause", action)
	}
}

func TestIdleResumeAfterDelay(t *testing.T) {
	base := time.Unix(1700000000, 0)
	g := NewIdleGuard(IdleConfig{GPU: true, Minutes: 5}, &staticSampler{GPUSample{GPU: 0, MiB: 0}})
	g.SetClock(func() time.Time { return base })
	g.lastBusy = base.Add(-10 * time.Minute)
	action, _ := g.Evaluate(context.Background())
	if action != IdleResume {
		t.Fatalf("action = %d, want IdleResume", action)
	}
}

func TestIdleResumeWaitsForDelay(t *testing.T) {
	base := time.Unix(1700000000, 0)
	g := NewIdleGuard(IdleConfig{GPU: true, Minutes: 5}, &staticSampler{GPUSample{GPU: 0, MiB: 0}})
	g.SetClock(func() time.Time { return base })
	g.lastBusy = base.Add(-1 * time.Minute) // only 1 minute idle, need 5
	action, _ := g.Evaluate(context.Background())
	if action != IdleNone {
		t.Fatalf("action = %d, want IdleNone (still within delay)", action)
	}
}

func TestIdleSampleErrorHolds(t *testing.T) {
	g := NewIdleGuard(IdleConfig{GPU: true}, errSampler{})
	action, _ := g.Evaluate(context.Background())
	if action != IdleNone {
		t.Fatalf("action = %d, want IdleNone on sample error", action)
	}
}

type errSampler struct{}

func (errSampler) Sample() (GPUSample, error) {
	return GPUSample{}, &sampleErr{}
}

type sampleErr struct{}

func (s *sampleErr) Error() string { return "sample failed" }

func TestReadIdleConfigDefaults(t *testing.T) {
	cfg, err := ReadIdleConfig("/nonexistent/idle-engines.json")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	def := DefaultIdleConfig()
	if cfg.GPU != def.GPU || cfg.MiB != def.MiB || cfg.Limit != def.Limit {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
}