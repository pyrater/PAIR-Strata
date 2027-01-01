// SPDX-License-Identifier: Apache-2.0
//
// worker is the pre-login worker's state machine. It owns the broker while it is
// serving, waits for the network before starting, hands off safely to the desktop
// on request, pauses on session uncertainty and manual-off, and preserves the
// idle GPU/VRAM protections. Every external dependency is injected so the whole
// machine is exercised deterministically on any host.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Phase is the worker's lifecycle phase.
type Phase int

const (
	// PhaseWaitingNetwork means the worker is waiting for the network to come up.
	PhaseWaitingNetwork Phase = iota
	// PhaseStarting means the worker is acquiring ownership and starting the broker.
	PhaseStarting
	// PhaseServing means the worker owns the broker and is serving PAIR.
	PhaseServing
	// PhasePaused means the worker holds engines off (idle, manual, or uncertainty).
	PhasePaused
	// PhaseManualOff means an operator turned the worker off.
	PhaseManualOff
	// PhaseDraining means the worker is finishing active jobs before handoff.
	PhaseDraining
	// PhaseStopped means the worker has released ownership and is exiting.
	PhaseStopped
)

// String renders the phase for logs and the owner record.
func (p Phase) String() string {
	switch p {
	case PhaseWaitingNetwork:
		return "waiting-network"
	case PhaseStarting:
		return "starting"
	case PhaseServing:
		return "serving"
	case PhasePaused:
		return "paused"
	case PhaseManualOff:
		return "manual-off"
	case PhaseDraining:
		return "draining"
	default:
		return "stopped"
	}
}

// WorkerAction is the decision a single Step produces.
type WorkerAction int

const (
	// ActionNone means no engine change this step.
	ActionNone WorkerAction = iota
	// ActionPause means stop the auto-manageable engines.
	ActionPause
	// ActionResume means start the paused engines.
	ActionResume
	// ActionHandoff means drain and release ownership, then exit.
	ActionHandoff
	// ActionStop means an operator turned the worker off; release and exit.
	ActionStop
)

// HandoffRequest is the file the desktop writes to request the handoff.
type HandoffRequest struct {
	RequestedAt int64  `json:"requestedAt"`
	Reason      string `json:"reason,omitempty"`
}

// Command is the file the tray writes to send one-shot operator commands.
type Command struct {
	Command string `json:"command"`
	At      int64  `json:"at"`
}

// Worker is the pre-login worker.
type Worker struct {
	basalt  *basalt
	paths   *Paths
	owner   *OwnerLock
	broker  Broker
	icarus  Icarus
	session SessionSource
	net     Prober
	idle    *IdleGuard

	// clock, sleep and log are injectable for deterministic tests.
	clock func() time.Time
	sleep func(time.Duration)
	log   func(format string, args ...any)

	// interval is the serve-loop poll period.
	interval time.Duration

	phase     Phase
	manualOff bool

	// bootedAt is when Run started serving. Handoff requests older than this
	// are stale leftovers from an earlier boot and are ignored.
	bootedAt time.Time
}

// WorkerDeps bundles the worker's dependencies.
type WorkerDeps struct {
	Paths    *Paths
	Owner    *OwnerLock
	Broker   Broker
	Icarus   Icarus
	Session  SessionSource
	Net      Prober
	Idle     *IdleGuard
	Clock    func() time.Time
	Sleep    func(time.Duration)
	Log      func(format string, args ...any)
	Interval time.Duration
}

// NewWorker builds a worker from its dependencies.
func NewWorker(deps WorkerDeps) *Worker {
	w := &Worker{
		paths:    deps.Paths,
		owner:    deps.Owner,
		broker:   deps.Broker,
		icarus:   deps.Icarus,
		session:  deps.Session,
		net:      deps.Net,
		idle:     deps.Idle,
		clock:    deps.Clock,
		sleep:    deps.Sleep,
		log:      deps.Log,
		interval: deps.Interval,
	}
	if w.clock == nil {
		w.clock = time.Now
	}
	if w.sleep == nil {
		w.sleep = time.Sleep
	}
	if w.log == nil {
		w.log = func(string, ...any) {}
	}
	if w.interval <= 0 {
		w.interval = 2 * time.Second
	}
	return w
}

// Phase returns the current phase.
func (w *Worker) Phase() Phase { return w.phase }

// Run executes the worker lifecycle: wait for the network, acquire ownership,
// start the broker, serve until handoff or stop, then drain and release.
func (w *Worker) Run(ctx context.Context) error {
	cfg, err := ReadConfig(w.paths.ConfigPath())
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		w.log("prelogin: disabled, not serving")
		return nil
	}

	// Wait for the network (Wi-Fi delay/retry).
	w.phase = PhaseWaitingNetwork
	w.log("prelogin: waiting for network")
	if err := w.waitNetwork(ctx); err != nil {
		return err
	}

	w.bootedAt = w.clock()
	// Acquire single ownership.
	w.phase = PhaseStarting
	if err := w.owner.Acquire(w.phase.String()); err != nil {
		if errors.Is(err, ErrOwned) {
			w.log("prelogin: %v", err)
			return nil
		}
		return err
	}
	w.log("prelogin: ownership acquired")
	defer w.owner.closeMarker()
	releaseOnReturn := true
	defer func() {
		if releaseOnReturn {
			_ = w.owner.Release()
		}
	}()

	// Check again under the marker after Wi-Fi delay. The broker restores
	// persisted engine intent during startup, before its first notification.
	if w.session == nil {
		return fmt.Errorf("missing session source")
	}
	state, err := w.session.State()
	if err != nil || state != SessionNone {
		return err
	}
	cfg, err = ReadConfig(w.paths.ConfigPath())
	if err != nil || !cfg.Enabled || w.idle != nil && w.idle.cfg.Manual {
		return err
	}
	// A previous desktop lease must not outlive a disabled or removed preset.
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if err := w.clearLease(filepath.Join(home, ".pair-basalt-live.json")); err != nil {
		return err
	}
	preset, err := readPreset(w.paths.UserData)
	if err != nil {
		return err
	}
	if preset != nil {
		if w.idle == nil || w.icarus == nil {
			return errors.New("missing Basalt guard")
		}

		if w.basalt == nil {
			w.basalt = newBasalt(preset, w.paths.UserData, home)
		}
		w.idle.strict = true
		if action, err := w.Step(ctx); err != nil || action != ActionNone && action != ActionResume {
			return err
		}
		if err := w.basaltGuard(); err != nil {
			return err
		}
		w.basalt.verifyExit, err = trackChildren()
		if err != nil {
			return fmt.Errorf("cannot track Basalt descendants: %w", err)
		}
	}
	// Start the broker (single owner).
	if err := w.owner.check(); err != nil {
		return err
	}
	if err := w.broker.Start(ctx); err != nil {
		if w.basalt != nil {
			err = errors.Join(err, w.basalt.verifyExit())
		}
		releaseOnReturn = !errors.Is(err, errUnverifiedExit)
		return fmt.Errorf("prelogin: broker start: %w", err)
	}
	// From here only successful broker termination can clear the marker.
	releaseOnReturn = false

	// Serve loop.
	for {
		if err := w.owner.check(); err != nil {
			return errors.Join(err, w.stop())
		}
		action, err := w.Step(ctx)
		if err != nil {
			w.log("prelogin: step error: %v", err)
		}
		switch action {
		case ActionNone:
			if w.basalt != nil && w.phase != PhasePaused && w.idle.lastBusy.IsZero() {
				if err := w.tickBasalt(ctx); err != nil {
					return errors.Join(err, w.finish(ctx))
				}
			}
			if w.phase == PhaseStarting && (w.basalt == nil || w.basalt.live) {
				w.phase = PhaseServing
				w.announce("ready", "idle")
			}
		case ActionHandoff, ActionStop:
			return w.finish(ctx)
		case ActionPause:
			if w.phase != PhasePaused {
				drain, cancel := context.WithTimeout(ctx, 90*time.Second)
				err := w.drain(drain)
				cancel()
				if err != nil {
					return errors.Join(err, w.stop())
				}
			}
			if err := w.stopBasalt(); err != nil {
				return errors.Join(err, w.stop())
			}
			if err := w.broker.PauseAll(ctx); err != nil {
				return errors.Join(err, w.finish(ctx))
			}
			w.phase = PhasePaused
			w.announce("paused", "gpu")
		case ActionResume:
			if err := w.broker.ResumeAll(ctx); err != nil {
				return errors.Join(err, w.finish(ctx))
			}
			w.phase = PhaseStarting
			if w.basalt == nil {
				w.phase = PhaseServing
				w.announce("ready", "idle")
			}
		}

		// Heartbeat ownership so the desktop can see we are alive.
		if err := w.owner.Heartbeat(w.phase.String()); err != nil {
			return errors.Join(err, w.finish(ctx))
		}

		select {
		case <-ctx.Done():
			return w.finish(context.Background())
		case <-time.After(w.interval):
		}
	}
}

func (w *Worker) finish(ctx context.Context) error {
	w.phase = PhaseDraining
	_ = w.owner.Heartbeat(w.phase.String())
	drain, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return errors.Join(w.drain(drain), w.stop())
}

func (w *Worker) stop() error {
	stop := errors.Join(w.stopBasalt(), w.broker.Stop(context.Background()))
	if w.basalt != nil {
		stop = errors.Join(stop, w.basalt.verifyExit())
	}
	if stop != nil {
		return stop
	}
	w.phase = PhaseStopped
	return w.owner.Release()
}

func (w *Worker) drain(ctx context.Context) error {
	if err := w.owner.check(); err != nil {
		return err
	}
	if w.basalt != nil && w.basalt.live {
		if err := w.clearLease(w.basalt.lease); err != nil {
			return err
		}
	}
	if w.icarus != nil {
		for {
			if err := w.owner.check(); err != nil {
				return err
			}
			ack, err := w.icarus.Announce("draining", "pc", "{}")
			if err != nil || ack == nil || ack.Protocol != IcarusProtocol || !ack.Blocked || ack.Active < 0 {
				return errors.Join(fmt.Errorf("unconfirmed admission block"), err, w.broker.Drain(ctx))
			}
			if ack.Active == 0 {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
	return w.broker.Drain(ctx)
}

// waitNetwork waits for the network with backoff and retry.
func (w *Worker) waitNetwork(ctx context.Context) error {
	nw := NewNetWait(w.net, WithSleep(w.sleep))
	return nw.Wait(ctx)
}

// Step evaluates the current conditions and returns the action to take. It is the
// testable core of the serve loop.
func (w *Worker) Step(ctx context.Context) (WorkerAction, error) {
	// 1. Operator command (off/stop/on).
	if cmd, ok := w.readCommand(); ok {
		switch cmd.Command {
		case "off":
			w.manualOff = true
			return ActionStop, nil
		case "stop":
			return ActionStop, nil
		case "on":
			w.manualOff = false
		}
	}

	// 2. Opt-in switch flipped off while serving.
	cfg, err := ReadConfig(w.paths.ConfigPath())
	if err != nil || !cfg.Enabled {
		return ActionStop, nil
	}

	// 3. Desktop requested the handoff.
	if _, ok := w.readHandoff(); ok {
		return ActionHandoff, nil
	}

	// 4. Session uncertainty pauses rather than guesses.
	if w.session != nil {
		state, err := w.session.State()
		if err != nil {
			w.log("prelogin: session error: %v", err)
			return ActionPause, nil
		}
		switch state {
		case SessionUnknown:
			// Uncertainty: hold engines off until the session state is clear.
			return ActionPause, nil
		case SessionActive:
			// A user is logged in; the desktop may take over. Hand off.
			return ActionHandoff, nil
		}
	}

	// 5. Idle protection (GPU/VRAM/manual).
	if w.idle != nil {
		action, err := w.idle.Evaluate(ctx)
		if err != nil {
			w.log("prelogin: idle error: %v", err)
			return ActionNone, nil
		}
		switch action {
		case IdlePause:
			return ActionPause, nil
		case IdleResume:
			return ActionResume, nil
		}
	}
	return ActionNone, nil
}

// readCommand reads and consumes the command file.
func (w *Worker) readCommand() (*Command, bool) {
	data, err := os.ReadFile(w.paths.CommandPath())
	if err != nil {
		return nil, false
	}
	var cmd Command
	if err := json.Unmarshal(data, &cmd); err != nil {
		return nil, false
	}
	_ = os.Remove(w.paths.CommandPath())
	return &cmd, true
}

// readHandoff reads and consumes the handoff request file.
func (w *Worker) readHandoff() (*HandoffRequest, bool) {
	data, err := os.ReadFile(w.paths.HandoffPath())
	if err != nil {
		return nil, false
	}
	var req HandoffRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return nil, false
	}
	// Ignore a request left over from an earlier boot: the desktop writes the
	// handoff file at every login, and a worker that starts after that file
	// must not exit immediately.
	if !w.bootedAt.IsZero() && req.RequestedAt < w.bootedAt.UnixMilli() {
		_ = os.Remove(w.paths.HandoffPath())
		return nil, false
	}
	_ = os.Remove(w.paths.HandoffPath())
	return &req, true
}

// announce reports the worker's state to Icarus, best-effort.
func (w *Worker) announce(state, why string) {
	if w.icarus == nil || w.owner.check() != nil {
		return
	}
	telemetry := fmt.Sprintf(`{"phase":%q,"host":%q}`, w.phase.String(), hostname())
	if _, err := w.icarus.Announce(state, why, telemetry); err != nil {
		w.log("prelogin: icarus announce error: %v", err)
	}
}
