// SPDX-License-Identifier: Apache-2.0
//
// idle preserves the desktop's engine auto-pause protections while the pre-login
// worker is serving. It reads the same idle-engines.json the desktop writes and
// samples the GPU through the same pair-gpu-sample.exe, so the pre-login worker
// pauses engines on the exact same GPU/VRAM thresholds the desktop uses. Manual
// pause (cfg.manual) and the user's restore list (cfg.paused) are honoured, and
// engines the user turned off by hand (manual_off) are never touched.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// IdleConfig mirrors the desktop's idle-engines.json. Defaults match
// windows/desktop/src/electron/idle-engine.ts.
type IdleConfig struct {
	Display bool     `json:"display"`
	Exclude []string `json:"exclude"`
	Manual  bool     `json:"manual"`
	VRAM    bool     `json:"vram"`
	MiB     int      `json:"mib"`
	Input   bool     `json:"input"`
	GPU     bool     `json:"gpu"`
	Minutes int      `json:"minutes"`
	Limit   int      `json:"limit"`
	Paused  []string `json:"paused"`
}

// DefaultIdleConfig returns the desktop's factory defaults.
func DefaultIdleConfig() IdleConfig {
	return IdleConfig{
		Display: false,
		Exclude: []string{},
		Manual:  false,
		VRAM:    true,
		MiB:     256,
		Input:   false,
		GPU:     true,
		Minutes: 5,
		Limit:   10,
		Paused:  []string{},
	}
}

// ReadIdleConfig loads idle-engines.json. A missing or unreadable file falls back
// to the defaults so the worker still protects the engines.
func ReadIdleConfig(path string) (IdleConfig, error) {
	cfg := DefaultIdleConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		// A missing file is the normal pre-login state: fall back to the
		// defaults so the worker still protects the engines. Any other read
		// error is reported but the defaults still apply.
		if !os.IsNotExist(err) {
			return cfg, fmt.Errorf("read idle config: %w", err)
		}
		return cfg, nil
	}
	if len(data) == 0 {
		return cfg, nil
	}
	loaded := cfg
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &loaded); err != nil {
		return cfg, fmt.Errorf("parse idle config: %w", err)
	}
	// Only adopt fields the desktop actually persists; keep defaults otherwise.
	if loaded.GPU {
		cfg.GPU = true
	}
	cfg.VRAM = loaded.VRAM
	cfg.Manual = loaded.Manual
	cfg.Display = loaded.Display
	cfg.Input = loaded.Input
	if loaded.MiB > 0 {
		cfg.MiB = loaded.MiB
	}
	if loaded.Limit > 0 {
		cfg.Limit = loaded.Limit
	}
	if loaded.Minutes > 0 {
		cfg.Minutes = loaded.Minutes
	}
	if loaded.Exclude != nil {
		cfg.Exclude = loaded.Exclude
	}
	if loaded.Paused != nil {
		cfg.Paused = loaded.Paused
	}
	return cfg, nil
}

// GPUSample is one GPU/VRAM reading.
type GPUSample struct {
	// GPU is the aggregate GPU utilisation percent, or -1 when unavailable.
	GPU float64
	// MiB is the peak external VRAM in MiB, or -1 when unavailable.
	MiB float64
}

// GPUSampler produces GPU/VRAM readings.
type GPUSampler interface {
	Sample() (GPUSample, error)
}

// ExecGPUSampler drives pair-gpu-sample.exe, matching the desktop's invocation:
// pair-gpu-sample.exe <pid> <policyJSON> and a JSON reply {gpu, mib, rows}.
type ExecGPUSampler struct {
	// Exe is the path to pair-gpu-sample.exe.
	Exe string
	// PID is the caller's process id, passed as the first argument.
	PID int
	// Timeout bounds a single sample.
	Timeout time.Duration
}

// gpuSampleReply is the pair-gpu-sample.exe output shape.
type gpuSampleReply struct {
	GPU  *float64       `json:"gpu"`
	MiB  *float64       `json:"mib"`
	Rows map[string]any `json:"rows"`
}

// Sample execs the GPU sampler and parses its reply.
func (s *ExecGPUSampler) Sample() (GPUSample, error) {
	if s.Exe == "" {
		return GPUSample{}, fmt.Errorf("gpu sampler: executable not configured")
	}
	policy := `{"ports":{},"exclude":[]}`
	ctx := context.Background()
	if s.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, s.Exe, fmt.Sprintf("%d", s.PID), policy)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return GPUSample{}, fmt.Errorf("gpu sample: %w: %s", err, stderr.String())
	}
	var reply gpuSampleReply
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &reply); err != nil {
		return GPUSample{}, fmt.Errorf("gpu sample: parse reply: %w", err)
	}
	out := GPUSample{GPU: -1, MiB: -1}
	if reply.GPU != nil {
		out.GPU = *reply.GPU
	}
	if reply.MiB != nil {
		out.MiB = *reply.MiB
	}
	return out, nil
}

// IdleAction is what the guard decided.
type IdleAction int

const (
	// IdleNone means no engine change is needed.
	IdleNone IdleAction = iota
	// IdlePause means engines should be stopped.
	IdlePause
	// IdleResume means paused engines should be started.
	IdleResume
)

// IdleGuard applies the desktop's auto-pause policy to the pre-login worker.
type IdleGuard struct {
	strict  bool // Basalt must not launch or renew on unavailable counters.
	cfg     IdleConfig
	sampler GPUSampler
	// highSamples counts consecutive high-GPU readings; the desktop requires 2.
	highSamples int
	// lastBusy is when the engines were last busy; resume waits cfg.minutes after.
	lastBusy time.Time
	// now is the clock.
	now func() time.Time
}

// NewIdleGuard builds a guard from the config and sampler.
func NewIdleGuard(cfg IdleConfig, sampler GPUSampler) *IdleGuard {
	return &IdleGuard{cfg: cfg, sampler: sampler, now: time.Now}
}

// SetClock overrides the clock (tests).
func (g *IdleGuard) SetClock(now func() time.Time) { g.now = now }

// Evaluate samples the GPU and decides whether to pause or resume engines. It
// mirrors the desktop's hot/idle logic: two consecutive high-GPU samples or a high
// VRAM reading means busy; once idle for cfg.minutes with no busy signal, resume.
func (g *IdleGuard) Evaluate(ctx context.Context) (IdleAction, error) {
	// Nothing to protect: no GPU and no VRAM monitoring, and not manually paused.
	if !g.cfg.GPU && !g.cfg.VRAM && !g.cfg.Manual {
		return IdleNone, nil
	}
	// Manual pause holds engines off until the user resumes.
	if g.cfg.Manual {
		return IdlePause, nil
	}
	// A nil sampler (or a failed sample) carries no new information: hold the
	// accumulated state instead of guessing. Only a real reading resets the
	// consecutive-high counter.
	gpuHigh := false
	memoryHigh := false
	if g.strict && g.sampler == nil {
		return IdlePause, nil
	}
	if g.sampler != nil {
		sample, err := g.sampler.Sample()
		if g.strict && (err != nil || sample.GPU < 0 || sample.GPU > 100 || g.cfg.VRAM && sample.MiB < 0) {
			g.lastBusy = g.now()
			return IdlePause, nil
		}
		if err != nil {
			// A failed sample must not wake a paused worker; treat as unknown and hold.
			return IdleNone, nil
		}
		gpuHigh = g.cfg.GPU && sample.GPU >= 0 && sample.GPU >= float64(g.cfg.Limit)
		memoryHigh = g.cfg.VRAM && sample.MiB >= 0 && sample.MiB >= float64(g.cfg.MiB)
	}
	if gpuHigh {
		g.highSamples++
		if g.highSamples > 2 {
			g.highSamples = 2
		}
	} else if g.sampler != nil {
		g.highSamples = 0
	}
	hot := g.highSamples >= 2 || memoryHigh || g.strict && gpuHigh
	if hot {
		g.lastBusy = g.now()
		return IdlePause, nil
	}
	// Not busy: resume once idle for the configured delay.
	if !g.lastBusy.IsZero() && g.now().Sub(g.lastBusy) >= time.Duration(g.cfg.Minutes)*time.Minute {
		g.lastBusy = time.Time{}
		g.highSamples = 0
		return IdleResume, nil
	}
	return IdleNone, nil
}
