// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"time"
)

type EngineStatus struct {
	Engine      string `json:"engine"`
	Installed   bool   `json:"installed"`
	Running     bool   `json:"running"`
	Starting    bool   `json:"starting"`
	Enabled     bool   `json:"enabled"`
	ManualOff   bool   `json:"manual_off"`
	UserService bool   `json:"user_service"`
}

type Broker interface {
	Start(context.Context) error
	Stop(context.Context) error
	Ready() bool
	Installed(context.Context) ([]EngineStatus, error)
	PauseAll(context.Context) error
	ResumeAll(context.Context) error
	Drain(context.Context) error
}

type ProcBroker struct {
	Exe, Cluster string
	WorkerPaths  map[string]string
	ReadyTimeout time.Duration
	CmdOverride  func() *exec.Cmd
	cmd          *exec.Cmd
	client       *rpcClient
	ready        bool
	restore      map[string]bool
}

func (b *ProcBroker) startupArgs() []string {
	args := []string{"--cluster-dir", b.Cluster}
	var flags []string
	for flag := range b.WorkerPaths {
		flags = append(flags, flag)
	}
	sort.Strings(flags)
	for _, flag := range flags {
		args = append(args, flag, b.WorkerPaths[flag])
	}
	return args
}

var errUnverifiedExit = errors.New("broker shutdown not verified; retain ownership marker")

func (b *ProcBroker) Start(ctx context.Context) error {
	if b.cmd != nil {
		return fmt.Errorf("broker already started")
	}
	cmd := exec.Command(b.Exe, b.startupArgs()...)
	cmd.Dir = filepath.Dir(b.Exe)
	if b.CmdOverride != nil {
		cmd = b.CmdOverride()
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	b.cmd = cmd
	b.client = newRPCClient(stdout, stdin)
	timeout := b.ReadyTimeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// app:ready gates the scanner, not the optional engine manager.
	err = b.client.waitReady(ctx)
	if err == nil {
		_, err = b.Installed(ctx)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("broker readiness: %w", err), b.Stop(context.Background()))
	}
	b.ready = true
	return nil
}
func (b *ProcBroker) Ready() bool { return b.ready }
func (b *ProcBroker) Stop(ctx context.Context) error {
	if b.cmd == nil {
		return nil
	}
	cmd := b.cmd
	if b.ready {
		shutdown, cancel := context.WithTimeout(ctx, 3*time.Second)
		_, _ = b.client.call(shutdown, "shutdown", nil)
		cancel()
	}
	// EOF is the broker's other supported shutdown path, even during startup.
	b.client.stdin.Close()
	defer close(b.client.done)
	b.cmd = nil
	b.ready = false
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	limit := 20 * time.Second

	select {
	case err := <-done:
		if err != nil {
			return errors.Join(errUnverifiedExit, err)
		}
		return nil
	case <-time.After(limit):
		_ = cmd.Process.Kill()
		<-done
		return errUnverifiedExit
	}
}
func (b *ProcBroker) Installed(ctx context.Context) ([]EngineStatus, error) {
	raw, err := b.client.call(ctx, "engine:get-installed", nil)
	if err != nil {
		return nil, err
	}
	var reply struct {
		Engines []EngineStatus `json:"engines"`
	}
	if json.Unmarshal(raw, &reply) != nil || reply.Engines == nil {
		return nil, fmt.Errorf("invalid engine inventory")
	}
	return reply.Engines, nil
}
func (b *ProcBroker) PauseAll(ctx context.Context) error  { return b.change(ctx, true) }
func (b *ProcBroker) ResumeAll(ctx context.Context) error { return b.change(ctx, false) }
func (b *ProcBroker) change(ctx context.Context, pause bool) error {
	engines, err := b.Installed(ctx)
	if err != nil {
		return err
	}
	if b.restore == nil {
		b.restore = make(map[string]bool)
	}
	for _, e := range engines {
		if e.ManualOff || !e.Installed || e.Engine == "" {
			delete(b.restore, e.Engine)
			continue
		}
		method := "engine:start"
		if pause {
			if !e.Running && !e.Starting && !e.Enabled {
				continue
			}
			method = "engine:stop"
		} else if !b.restore[e.Engine] || e.Running || e.Starting {
			continue
		}
		if !e.UserService {
			raw, err := b.client.call(ctx, "engine:get-settings", map[string]string{"engine": e.Engine})
			if err != nil {
				return err
			}
			var owner struct {
				Adopted  *bool
				External json.RawMessage
			}
			if json.Unmarshal(raw, &owner) != nil || owner.Adopted == nil {
				return fmt.Errorf("missing engine ownership")
			}
			if *owner.Adopted || len(owner.External) > 0 {
				continue
			}
		}
		raw, err := b.client.call(ctx, method, map[string]any{"engine": e.Engine, "automatic": true})
		if err != nil {
			return err
		}
		var live EngineStatus
		if json.Unmarshal(raw, &live) != nil || live.Engine != e.Engine || pause && (live.Running || live.Starting || live.Enabled) || !pause && (!live.Enabled || live.ManualOff) {
			return fmt.Errorf("unconfirmed %s for %s", method, e.Engine)
		}
		// Automatic stop clears enabled intent. Remember only our own stops.
		if pause && e.Enabled && !live.ManualOff {
			b.restore[e.Engine] = true
		} else if !pause {
			delete(b.restore, e.Engine)
		}
	}
	return nil
}
func (b *ProcBroker) Drain(ctx context.Context) error {
	for {
		raw, err := b.client.call(ctx, "workloads:get-initial", nil)
		if err != nil {
			return err
		}
		var snapshot struct {
			Workloads []struct {
				State string `json:"state"`
			} `json:"workloads"`
		}
		if json.Unmarshal(raw, &snapshot) != nil || snapshot.Workloads == nil {
			return fmt.Errorf("invalid workloads snapshot")
		}
		idle := true
		for _, w := range snapshot.Workloads {
			switch w.State {
			case "failed", "completed", "cancelled":
			default:
				idle = false
			}
		}
		if idle {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}
