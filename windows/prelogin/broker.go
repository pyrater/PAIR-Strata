// SPDX-License-Identifier: Apache-2.0
//
// broker is the pre-login worker's single owner of nvpair-ui-broker. The desktop
// normally owns the broker; when the pre-login worker is serving, it owns the
// broker instead so there is exactly one owner of the broker/engine at a time.
// The worker spawns nvpair-ui-broker.exe and drives it over JSON-RPC 2.0 stdio.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// EngineStatus is the per-engine state reported by the broker.
type EngineStatus struct {
	Engine    string `json:"engine"`
	Running   bool   `json:"running"`
	Enabled   bool   `json:"enabled"`
	Starting  bool   `json:"starting"`
	ManualOff bool   `json:"manual_off"`
	Installed bool   `json:"installed"`
	Healthy   bool   `json:"healthy"`
}

// Broker is the control surface the worker uses. The worker owns exactly one
// broker; PauseAll/ResumeAll/Drain are the idle-protection and handoff actions.
type Broker interface {
	// Start spawns the broker and completes the readiness handshake.
	Start(ctx context.Context) error
	// Stop shuts the broker down and waits for it to exit.
	Stop(ctx context.Context) error
	// Ready reports whether the broker handshake completed.
	Ready() bool
	// Installed returns the installed engines with their current status.
	Installed(ctx context.Context) ([]EngineStatus, error)
	// PauseAll stops every auto-manageable engine, respecting manual-off.
	PauseAll(ctx context.Context) error
	// ResumeAll starts every enabled engine that is not running, respecting
	// manual-off.
	ResumeAll(ctx context.Context) error
	// Drain waits until no active workloads remain.
	Drain(ctx context.Context) error
}

// ProcBroker spawns nvpair-ui-broker.exe and speaks JSON-RPC over its stdio.
type ProcBroker struct {
	// Exe is the path to nvpair-ui-broker.exe.
	Exe string
	// WorkerPaths maps the broker's --*-path flags to sibling binaries.
	WorkerPaths map[string]string
	// ReadyTimeout bounds the readiness handshake.
	ReadyTimeout time.Duration
	// CmdOverride, when set, replaces the spawned command (tests).
	CmdOverride func() *exec.Cmd

	cmd    *exec.Cmd
	client *rpcClient
	ready  bool
}

// Start spawns the broker and waits for the readiness handshake.
func (b *ProcBroker) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	var cmd *exec.Cmd
	if b.CmdOverride != nil {
		cmd = b.CmdOverride()
	} else {
		if b.Exe == "" {
			return fmt.Errorf("broker: executable not configured")
		}
		cmd = exec.Command(b.Exe, b.startupArgs()...)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("broker stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("broker stdout: %w", err)
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("broker start: %w", err)
	}
	b.cmd = cmd
	b.client = newRPCClient(struct{ io.Reader; io.Writer }{stdout, stdin})

	// Readiness handshake: a lightweight call that the broker answers once it is
	// up. If it does not answer within ReadyTimeout, treat the broker as not ready.
	done := make(chan error, 1)
	go func() {
		_, err := b.client.Call("broker:status", nil)
		done <- err
	}()
	timer := time.NewTimer(b.readyTimeoutOr(10 * time.Second))
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("broker handshake: %w", err)
		}
		b.ready = true
		return nil
	case <-timer.C:
		return fmt.Errorf("broker handshake: timed out")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *ProcBroker) readyTimeoutOr(def time.Duration) time.Duration {
	if b.ReadyTimeout > 0 {
		return b.ReadyTimeout
	}
	return def
}

// startupArgs builds the broker's command line from the configured worker paths.
func (b *ProcBroker) startupArgs() []string {
	order := []string{
		"--scanner-path", "--node-info-path", "--proxy-path",
		"--workload-manager-path", "--cluster-manager-path", "--settings-path",
		"--manual-nodes-path", "--engine-manager-path", "--errors-path",
		"--scheduler-path",
	}
	var args []string
	for _, flag := range order {
		if p, ok := b.WorkerPaths[flag]; ok && p != "" {
			args = append(args, flag, p)
		}
	}
	return args
}

// Stop shuts the broker down and waits for it to exit.
func (b *ProcBroker) Stop(ctx context.Context) error {
	if b.cmd == nil || b.cmd.Process == nil {
		b.ready = false
		return nil
	}
	if b.client != nil {
		_, _ = b.client.Call("broker:shutdown", nil)
		b.client.Close()
	}
	done := make(chan error, 1)
	go func() { done <- b.cmd.Wait() }()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		_ = b.cmd.Process.Kill()
		<-done
	case <-ctx.Done():
		_ = b.cmd.Process.Kill()
		<-done
	}
	b.ready = false
	b.cmd = nil
	return nil
}

// Ready reports whether the handshake completed.
func (b *ProcBroker) Ready() bool { return b.ready }

// Installed returns the installed engines.
func (b *ProcBroker) Installed(ctx context.Context) ([]EngineStatus, error) {
	result, err := b.client.Call("engine:get-installed", nil)
	if err != nil {
		return nil, err
	}
	var engines []EngineStatus
	if err := json.Unmarshal(result, &engines); err != nil {
		return nil, fmt.Errorf("broker: decode installed engines: %w", err)
	}
	return engines, nil
}

// PauseAll stops every auto-manageable engine, respecting manual-off.
func (b *ProcBroker) PauseAll(ctx context.Context) error {
	engines, err := b.Installed(ctx)
	if err != nil {
		return err
	}
	for _, e := range engines {
		if e.ManualOff || !e.Running {
			continue
		}
		if _, err := b.client.Call("engine:stop", map[string]any{"engine": e.Engine, "automatic": true}); err != nil {
			return fmt.Errorf("broker: stop %s: %w", e.Engine, err)
		}
	}
	return nil
}

// ResumeAll starts every enabled engine that is not running, respecting manual-off.
func (b *ProcBroker) ResumeAll(ctx context.Context) error {
	engines, err := b.Installed(ctx)
	if err != nil {
		return err
	}
	for _, e := range engines {
		if e.ManualOff || !e.Enabled || e.Running {
			continue
		}
		if _, err := b.client.Call("engine:start", map[string]any{"engine": e.Engine, "automatic": true}); err != nil {
			return fmt.Errorf("broker: start %s: %w", e.Engine, err)
		}
	}
	return nil
}

// Drain waits until no active workloads remain.
func (b *ProcBroker) Drain(ctx context.Context) error {
	for {
		result, err := b.client.Call("workloads:active", nil)
		if err != nil {
			return err
		}
		var active int
		if err := json.Unmarshal(result, &active); err != nil {
			return fmt.Errorf("broker: decode active workloads: %w", err)
		}
		if active == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}