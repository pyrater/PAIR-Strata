// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func (s *desiredStateStore) readIntent() (desiredStateFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}
func (s *desiredStateStore) edit(fn func(*desiredStateFile) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return errors.New("no user data directory is available")
	}
	v, err := s.load()
	if err != nil {
		return err
	}
	if err = fn(&v); err != nil {
		return err
	}
	return s.save(v)
}

var errManualOff = errors.New("engine manually disabled, use Start to enable it")

func (s *desiredStateStore) checkStart(engine string, explicit bool) error {
	v, err := s.readIntent()
	if err != nil {
		return err
	}
	if v.ManualOff[engine] && !explicit {
		return errManualOff
	}
	return nil
}

// Serialize the two flags into the same atomic state-file replacement.
func (s *desiredStateStore) intent(engine string, on, automatic bool) error {
	return s.edit(func(v *desiredStateFile) error {
		if on && automatic && v.ManualOff[engine] {
			return errManualOff
		}
		if !automatic {
			if v.ManualOff == nil {
				v.ManualOff = map[string]bool{}
			}
			if on {
				delete(v.ManualOff, engine)
			} else {
				v.ManualOff[engine] = true
			}
		}
		v.Engines[engine] = on
		return nil
	})
}

const poppyUnit = "poppy-strata-qwen4.service"
const poppyPort = 17832

func poppyHost() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	h, _ := os.Hostname()
	return strings.EqualFold(strings.Split(h, ".")[0], "poppy")
}
func ownsUnit(cgroup string, uid int) bool {
	for _, line := range strings.Split(cgroup, "\n") {
		if strings.HasPrefix(line, fmt.Sprintf("0::/user.slice/user-%d.slice/user@%d.service/", uid, uid)) && strings.HasSuffix(line, "/"+poppyUnit) {
			return true
		}
	}
	return false
}
func isPoppyListener(port int) bool {
	if port != poppyPort || !poppyHost() {
		return false
	}
	pid, _, ok := pidOnPort(port)
	if !ok {
		return false
	}
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cgroup")
	return err == nil && ownsUnit(string(raw), os.Getuid())
}

type unitCommand func(context.Context, string) (string, error)

func userUnit(parent context.Context, op string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 55*time.Second)
	defer cancel()
	args := []string{"--user", "--no-pager", op, poppyUnit}
	if op == "show" {
		args = append(args, "--property=UnitFileState", "--value")
	}
	b, err := exec.CommandContext(ctx, "/usr/bin/systemctl", args...).Output()
	if err != nil {
		return "", fmt.Errorf("systemctl --user %s %s failed: %w", op, poppyUnit, err)
	}
	return strings.TrimSpace(string(b)), nil
}
func (s *desiredStateStore) changeUnit(ctx context.Context, start, auto bool, run unitCommand) error {
	mode, err := run(ctx, "show")
	if err != nil {
		return err
	}
	if mode != "enabled" && mode != "disabled" && mode != "static" {
		return fmt.Errorf("unsupported %s unit state %q", poppyUnit, mode)
	}
	if !start {
		disable := !auto && mode == "enabled"
		err = s.edit(func(v *desiredStateFile) error {
			v.PoppyUnit = true
			v.RestoreBoot = v.RestoreBoot || disable
			return nil
		})
		if err != nil {
			return err
		}
		_, stopErr := run(ctx, "stop")
		if !disable {
			return stopErr
		}
		_, err = run(ctx, "disable")
		if err == nil {
			var now string
			now, err = run(ctx, "show")
			if err == nil && now != "disabled" {
				err = errors.New("service startup still enabled")
			}
		}
		return errors.Join(stopErr, err)
	}
	v, err := s.readIntent()
	if err != nil {
		return err
	}
	if auto && v.ManualOff["strata"] {
		return errManualOff
	}
	if _, err = run(ctx, "start"); err != nil {
		return err
	}
	if v.RestoreBoot && !auto {
		if _, err = run(ctx, "enable"); err != nil {
			return err
		}
		now, err := run(ctx, "show")
		if err != nil {
			return err
		}
		if now != "enabled" {
			return errors.New("service startup not restored")
		}
		return s.edit(func(v *desiredStateFile) error { v.RestoreBoot = false; return nil })
	}
	return nil
}
func (e *Executor) stopUnit(st *engineState, engine string, auto bool) (bool, error) {
	if engine != "strata" || !poppyHost() {
		return false, nil
	}
	st.mu.Lock()
	port, ready := st.port, st.plat.Runtime.Ready
	st.mu.Unlock()
	v, err := e.desired.readIntent()
	if err != nil {
		return true, err
	}
	if !v.PoppyUnit && !isPoppyListener(port) {
		return false, nil
	}
	if port != poppyPort || ready == nil {
		return true, errors.New("Poppy service port mismatch")
	}
	if !isPoppyListener(port) && probeListener(context.Background(), ready, port) != listenerProbeRefused {
		return true, errors.New("could not verify Poppy listener ownership")
	}
	err = e.desired.changeUnit(context.Background(), false, auto, userUnit)
	if !e.waitUnavailable(ready, port, 20*time.Second) {
		return true, errors.Join(err, errors.New("Poppy service listener did not close"))
	}
	e.markStopped(st, engine)
	return true, err
}
func (e *Executor) startUnit(ctx context.Context, st *engineState, engine string, port int, opts startOpts) (bool, error) {
	if engine != "strata" || !poppyHost() {
		return false, nil
	}
	v, err := e.desired.readIntent()
	if err != nil {
		return true, err
	}
	if !v.PoppyUnit && !isPoppyListener(port) {
		return false, nil
	}
	ready := st.plat.Runtime.Ready
	if opts.RequireOwned || port != poppyPort || ready == nil {
		return true, errors.New("Strata is managed by Poppy's user service")
	}
	if !isPoppyListener(port) && probeListener(ctx, ready, port) != listenerProbeRefused {
		return true, errors.New("port 17832 busy or unverifiable")
	}
	if err = e.desired.changeUnit(ctx, true, !opts.Explicit, userUnit); err != nil {
		return true, err
	}
	if err = e.waitReady(ctx, ready, port, time.Now()); err != nil {
		return true, err
	}
	if !isPoppyListener(port) {
		return true, errors.New("service listener identity mismatch")
	}
	return true, nil
}
