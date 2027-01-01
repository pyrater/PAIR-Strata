// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Only the desktop's saved, explicitly enabled preset is eligible. Never
// accept launch parameters, paths or commands from worker-link.
type preset struct {
	Exe, Source, Alias string
	Enabled            bool
	ManualOff          json.RawMessage
	Config             struct {
		Version int
		Models  []map[string]json.RawMessage
		Engine  map[string]json.RawMessage
	}
}

var modelID = regexp.MustCompile(`^[A-Za-z0-9_./:+@-]{1,180}$`)

func readPreset(dir string) (*preset, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "basalt-pair.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p preset
	if err = json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &p); err != nil {
		return nil, err
	}
	if !p.Enabled || string(p.ManualOff) == "true" {
		return nil, nil
	}
	// A missing manualOff is allowed by the desktop, but JSON null isn't a boolean.
	if p.ManualOff != nil && string(p.ManualOff) != "false" {
		return nil, errors.New("invalid manualOff")
	}
	if p.Config.Version != 2 || len(p.Config.Models) != 1 || !modelID.MatchString(p.Alias) || !strings.EqualFold(filepath.Base(p.Exe), "basalt.exe") {
		return nil, errors.New("invalid Basalt preset")
	}
	m := p.Config.Models[0]
	var alias, model string
	if json.Unmarshal(m["alias"], &alias) != nil || alias != p.Alias || json.Unmarshal(m["model"], &model) != nil || model == "" {
		return nil, errors.New("invalid Basalt model or alias")
	}
	if !filepath.IsAbs(model) {
		model = filepath.Join(dir, model)
	}
	for _, path := range []string{p.Exe, model, p.Source} {
		if !filepath.IsAbs(path) || strings.HasPrefix(filepath.ToSlash(path), "//") {
			return nil, errors.New("expected local Basalt path")
		}
	}
	for _, path := range []string{p.Exe, model} {
		if st, e := os.Stat(path); e != nil || !st.Mode().IsRegular() {
			return nil, errors.New("missing Basalt executable or model")
		}
	}
	for _, k := range []string{"vision", "max-context", "max-running"} {
		if v := p.Config.Engine[k]; v != nil && m[k] == nil {
			m[k] = v
		}
	}
	m["model"], _ = json.Marshal(model)
	m["gpu"] = json.RawMessage("0")
	return &p, nil
}
func (p *preset) localConfig() []byte {
	data, _ := json.Marshal(map[string]any{"version": 2, "models": p.Config.Models, "server": map[string]any{"host": "127.0.0.1", "port": 17836}})
	return data
}

type basalt struct {
	verifyExit    func() error
	preset        *preset
	lease, config string
	cmd           *exec.Cmd
	done          chan struct{}
	deadline      time.Time
	live          bool
	listener      func() (int, error)
	compatible    func(context.Context) bool
	client        *http.Client
}

func newBasalt(p *preset, dir, home string) *basalt {
	return &basalt{preset: p, lease: filepath.Join(home, ".pair-basalt-live.json"), config: filepath.Join(dir, "basalt-local.json"), listener: basaltListener,
		compatible: func(ctx context.Context) bool {
			ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=compute_cap", "--format=csv,noheader", "-i", "0").Output()
			if err == nil {
				switch strings.TrimSpace(string(out)) {
				case "8.0", "8.6", "8.9":
					return true
				}
			}
			return false
		}, client: &http.Client{Timeout: 1500 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func writePrivate(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".prelogin-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func (b *basalt) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:17836"+path, nil)
	if err != nil {
		return err
	}
	res, err := b.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("Basalt %s: %d", path, res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}
func (w *Worker) clearLease(path string) error {
	if err := w.owner.check(); err != nil {
		return err
	}
	if w.basalt != nil && w.basalt.cmd != nil {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return nil
		}
		var lease struct{ Generation string }
		if err != nil || json.Unmarshal(data, &lease) != nil || lease.Generation != w.owner.generation {
			return ErrOwned
		}
		if err := w.owner.check(); err != nil {
			return err
		}
	}
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
func (w *Worker) basaltGuard() error {
	if err := w.owner.check(); err != nil {
		return err
	}
	p, err := readPreset(w.paths.UserData)
	old := w.basalt.preset
	if err != nil || p == nil || p.Exe != old.Exe || p.Source != old.Source || !bytes.Equal(p.localConfig(), old.localConfig()) {
		return errors.New("Basalt disabled or preset changed")
	}
	cfg, err := ReadConfig(w.paths.ConfigPath())
	if err != nil || !cfg.Enabled {
		return errors.New("prelogin disabled")
	}
	idle, err := ReadIdleConfig(w.paths.IdlePath())
	if err != nil || idle.Manual {
		return errors.New("idle guard unavailable or paused")
	}
	if _, ok := w.readHandoff(); ok {
		return errors.New("desktop requested handoff")
	}
	state, err := w.session.State()
	if err != nil || state != SessionNone {
		return errors.New("no longer pre-login")
	}
	return w.owner.check()
}

// Poll once per worker step so even a four minute load remains interruptible.
func (w *Worker) tickBasalt(ctx context.Context) error {
	b := w.basalt
	if err := w.basaltGuard(); err != nil {
		return err
	}
	probe, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := w.broker.Installed(probe)
	if err != nil {
		return err
	}
	found := false
	for _, e := range rows {
		if e.Engine == "strata" {
			if found || e.Enabled || e.Running || e.Starting {
				return errors.New("Strata conflict")
			}
			found = true
		}
	}
	if !found {
		return errors.New("unknown Strata status")
	}
	if b.cmd == nil {
		if !b.compatible(ctx) {
			return errors.New("unsupported or unavailable GPU 0")
		}
		if err := w.owner.check(); err != nil {
			return err
		}
		if err := writePrivate(b.config, b.preset.localConfig()); err != nil {
			return err
		}
		if pid, err := b.listener(); err != nil || pid != 0 {
			return errors.New("Basalt port not free")
		}
		if err := w.basaltGuard(); err != nil {
			return err
		}
		cmd := exec.Command(b.preset.Exe, "serve", "--config", b.config)
		cmd.Dir = filepath.Dir(b.preset.Source)
		if err := cmd.Start(); err != nil {
			return err
		}
		b.cmd = cmd
		b.done = make(chan struct{})
		done := b.done
		go func() { _ = cmd.Wait(); close(done) }()
		b.deadline = w.clock().Add(240 * time.Second)
		return nil
	}
	select {
	case <-b.done:
		return errors.New("Basalt exited")
	default:
	}
	if !b.live && !w.clock().Before(b.deadline) {
		return errors.New("Basalt load timeout")
	}
	pid, err := b.listener()
	if err != nil {
		return err
	}
	if pid == 0 && !b.live {
		return nil
	}
	if pid != b.cmd.Process.Pid {
		return errors.New("not the owned Basalt listener")
	}
	var h struct{ Loaded bool }
	if b.get(ctx, "/health", &h) != nil || !h.Loaded {
		if b.live {
			return errors.New("Basalt lost health")
		}
		return nil
	}
	var list struct {
		Data []struct {
			ID, State string
			Loaded    *bool
		}
	}
	if b.get(ctx, "/v1/models", &list) != nil || len(list.Data) != 1 || list.Data[0].ID != b.preset.Alias || list.Data[0].State == "unloaded" || list.Data[0].Loaded != nil && !*list.Data[0].Loaded {
		return errors.New("Basalt model mismatch")
	}
	if err := w.basaltGuard(); err != nil {
		return err
	}
	if owner, err := b.listener(); err != nil || owner != pid {
		return errors.New("Basalt listener changed")
	}
	if err := w.owner.check(); err != nil {
		return err
	}
	data, _ := json.Marshal(map[string]any{"Model": b.preset.Alias, "Detected": false, "Until": w.clock().Unix() + 18, "Generation": w.owner.generation})
	if err := writePrivate(b.lease, data); err != nil {
		return err
	}
	b.live = true
	report, _ := json.Marshal(map[string]any{"Model": b.preset.Alias, "State": "ready", "Remote": false, "PairVersion": "2.9.0"})
	if err := w.owner.check(); err != nil {
		return err
	}
	ack, err := w.icarus.Announce("basalt", "idle", string(report))
	if err != nil || ack == nil || ack.Protocol != IcarusProtocol || ack.Blocked || ack.Active < 0 {
		return errors.Join(errors.New("unconfirmed Basalt report"), err)
	}
	return nil
}
func (w *Worker) stopBasalt() error {
	b := w.basalt
	if b == nil || b.cmd == nil {
		return nil
	}
	err := w.clearLease(b.lease)
	if b.live && err == nil {
		_, _ = w.icarus.Announce("basalt", "idle", `{"State":"off","Remote":false}`)
	}
	// Never kill an arbitrary port owner. Wait on the exact process handle.
	_ = b.cmd.Process.Kill()
	select {
	case <-b.done:
	case <-time.After(10 * time.Second):
		return errUnverifiedExit
	}
	if b.cmd.ProcessState == nil {
		return errUnverifiedExit
	}
	if pid, e := b.listener(); e != nil || pid != 0 || err != nil {
		return errUnverifiedExit
	}
	b.cmd = nil
	b.live = false
	return nil
}
