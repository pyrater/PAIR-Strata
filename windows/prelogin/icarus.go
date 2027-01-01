// SPDX-License-Identifier: Apache-2.0
//
// icarus coordinates the pre-login worker with the Icarus gateway using the
// existing pair-worker-link.exe one-shot CLI. The desktop idle engine already
// execs that binary with positional args [clusterDir, state, why, telemetryJSON]
// and validates an "icarus-pause-1" reply; the pre-login worker reuses the exact
// same contract so there is one coordination path, not two.
//
// The worker-link binary is exec'd rather than imported: it is a one-shot CLI,
// and importing it would drag in the nvpair-shared module whose go.mod replace
// (../shared) only resolves inside the build tree. Exec keeps this module
// dependency-free and cross-buildable.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// IcarusProtocol is the reply protocol the worker-link binary emits, matching the
// desktop idle engine's expectation.
const IcarusProtocol = "icarus-pause-1"

// Ack is the parsed reply from pair-worker-link.exe.
type Ack struct {
	// Protocol must equal IcarusProtocol.
	Protocol string `json:"protocol"`
	// Active is the number of active PAIR jobs reported by the gateway.
	Active int `json:"active"`
	// Blocked reports whether the gateway is blocking new work.
	Blocked bool `json:"blocked"`
	// Resume reports whether the gateway wants the worker to resume.
	Resume bool `json:"resume"`
	// States carries any per-state notes the gateway returned.
	States map[string]string `json:"states,omitempty"`
}

// Icarus announces the worker's state to the gateway and returns its reply.
type Icarus interface {
	Announce(state, why, telemetry string) (*Ack, error)
}

// ExecIcarus drives pair-worker-link.exe as a one-shot child process.
type ExecIcarus struct {
	// LinkExe is the path to pair-worker-link.exe.
	LinkExe string
	// ClusterDir is the paired identity directory passed as the first argument.
	ClusterDir string
	// Timeout bounds a single announcement.
	Timeout time.Duration
}

// Announce execs the worker-link binary and parses its reply.
func (e *ExecIcarus) Announce(state, why, telemetry string) (*Ack, error) {
	if e.LinkExe == "" {
		return nil, fmt.Errorf("icarus: link executable not configured")
	}
	args := []string{e.ClusterDir, state, why, telemetry}
	cmd := exec.Command(e.LinkExe, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if e.Timeout > 0 {
		done := make(chan error, 1)
		go func() { done <- cmd.Run() }()
		timer := time.NewTimer(e.Timeout)
		defer timer.Stop()
		select {
		case err := <-done:
			if err != nil {
				return nil, fmt.Errorf("icarus announce: %w: %s", err, strings.TrimSpace(stderr.String()))
			}
		case <-timer.C:
			_ = cmd.Process.Kill()
			return nil, fmt.Errorf("icarus announce: timed out after %s", e.Timeout)
		}
	} else {
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("icarus announce: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
	}
	return parseAck(stdout.Bytes())
}

// parseAck decodes the worker-link reply and validates the protocol.
func parseAck(data []byte) (*Ack, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, fmt.Errorf("icarus: empty reply")
	}
	var ack Ack
	if err := json.Unmarshal([]byte(trimmed), &ack); err != nil {
		return nil, fmt.Errorf("icarus: parse reply: %w", err)
	}
	if ack.Protocol != IcarusProtocol {
		return nil, fmt.Errorf("icarus: unexpected protocol %q (want %q)", ack.Protocol, IcarusProtocol)
	}
	return &ack, nil
}
