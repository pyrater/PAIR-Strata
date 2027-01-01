// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
}
func fixturePreset(t *testing.T, dir string) string {
	t.Helper()
	exe := filepath.Join(dir, "basalt.exe")
	put(t, exe, "#!/bin/sh\nexec sleep 30\n")
	put(t, filepath.Join(dir, "model.gguf"), "fixture")
	raw, _ := json.Marshal(map[string]any{"exe": exe, "source": filepath.Join(dir, "source.json"), "alias": "model:1", "enabled": true, "manualOff": false, "config": map[string]any{"version": 2, "models": []any{map[string]any{"model": "model.gguf", "alias": "model:1", "gpu": 9}}, "server": map[string]any{"host": "0.0.0.0", "port": 80}, "engine": map[string]any{"max-context": 131072}}})
	body := "\ufeff" + string(raw)
	put(t, filepath.Join(dir, "basalt-pair.json"), body)
	return body
}
func TestBasaltPreset_OnlyEnabledMatchingLocalModel(t *testing.T) {
	dir := t.TempDir()
	body := fixturePreset(t, dir)
	p, err := readPreset(dir)
	if err != nil {
		t.Fatal(err)
	}
	local := string(p.localConfig())
	for _, want := range []string{`"host":"127.0.0.1"`, `"port":17836`, `"gpu":0`, `"max-context":131072`} {
		if !strings.Contains(local, want) {
			t.Fatal(local)
		}
	}
	for _, tc := range []struct {
		old, new string
		bad      bool
	}{{`"manualOff":false`, `"manualOff":true`, false}, {`"enabled":true`, `"enabled":false`, false}, {`"manualOff":false`, `"manualOff":null`, true}, {"model:1", "wrong", true}, {"model:1", "not valid", true}, {"model.gguf", "missing", true}, {"basalt.exe", "other.exe", true}, {`"version":2`, `"version":1`, true}} {
		put(t, filepath.Join(dir, "basalt-pair.json"), strings.Replace(body, tc.old, tc.new, 1))
		if got, e := readPreset(dir); got != nil || (e != nil) != tc.bad {
			t.Fatalf("%s: %v %v", tc.new, got, e)
		}
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type linkFunc func(string, string, string) (*Ack, error)

func (f linkFunc) Announce(state, why, data string) (*Ack, error) { return f(state, why, data) }

type leaseCheckingBroker struct {
	fakeBroker
	lease string
}

func (b *leaseCheckingBroker) Start(ctx context.Context) error {
	if _, e := os.Stat(b.lease); !os.IsNotExist(e) {
		return errors.New("stale lease reached proxy startup")
	}
	return b.fakeBroker.Start(ctx)
}
func TestBasalt_OffAtBootClearsPreviousLease(t *testing.T) {
	w, p := newTestWorker(t, &fakeSession{state: SessionNone}, nil)
	writeConfig(t, p, true)
	put(t, filepath.Join(p.UserData, "basalt-pair.json"), `{"enabled":false,"manualOff":true}`)
	b := &leaseCheckingBroker{lease: filepath.Join(p.UserData, ".pair-basalt-live.json")}
	w.broker = b
	put(t, b.lease, `{"Model":"old","Until":1700000012}`)
	put(t, p.HandoffPath(), `{"requestedAt":1700000000000}`)
	if err := w.Run(context.Background()); err != nil || !b.started || w.basalt != nil {
		t.Fatal(err)
	}
}

func TestBasaltWorker_LeaseDrainAndConfirmedExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("synthetic POSIX child")
	}
	for _, mode := range []string{"handoff", "manual-off", "gaming", "session", "alias", "occupied", "conflict", "disabled", "unsupported", "unknown", "lingering", "loading-off", "timeout", "descendant", "redirect", "replacement"} {
		t.Run(mode, func(t *testing.T) {
			s := &fakeSession{state: SessionNone}
			sampler := &staticSampler{}
			w, paths := newTestWorker(t, s, NewIdleGuard(DefaultIdleConfig(), sampler))
			writeConfig(t, paths, mode != "disabled")
			body := fixturePreset(t, paths.UserData)
			p, err := readPreset(paths.UserData)
			if err != nil {
				t.Fatal(err)
			}
			b := newBasalt(p, paths.UserData, paths.UserData)
			w.basalt = b
			broker := w.broker.(*fakeBroker)
			broker.engines = []EngineStatus{{Engine: "strata", Enabled: mode == "conflict"}}
			b.compatible = func(context.Context) bool { return mode != "unsupported" }
			if mode == "unknown" {
				sampler.sample.GPU = -1
			}
			b.listener = func() (int, error) {
				if mode == "occupied" {
					return 123, nil
				}
				if b.cmd == nil {
					return 0, nil
				}
				select {
				case <-b.done:
					if mode == "lingering" {
						return 123, nil
					}
					return 0, nil
				default:
					return b.cmd.Process.Pid, nil
				}
			}
			off := func() {
				put(t, filepath.Join(paths.UserData, "basalt-pair.json"), strings.Replace(body, `"manualOff":false`, `"manualOff":true`, 1))
			}
			b.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "127.0.0.1:17836" || r.Method != "GET" {
					t.Fatal(r.URL)
				}
				raw := `{"loaded":true}`
				switch r.URL.Path {
				case "/health":
					if mode == "timeout" {
						b.deadline = w.clock()
						raw = `{"loaded":false}`
					}
					if mode == "loading-off" {
						off()
						raw = `{"loaded":false}`
					}
				case "/v1/models":
					if mode == "replacement" {
						put(t, paths.OwnerPath(), `{"generation":"successor","pid":1}`)
						put(t, b.lease, `{"Generation":"successor"}`)
					}
					if mode == "redirect" {
						return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://invalid.example/"}}, Body: http.NoBody}, nil
					}
					raw = `{"data":[{"id":"model:1"}]}`
					if mode == "alias" {
						raw = `{"data":[{"id":"other"}]}`
					}
				default:
					t.Fatal(r.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
			})
			ready, withdrawn, drained := false, false, false
			w.icarus = linkFunc(func(state, why, data string) (*Ack, error) {
				if _, e := os.Stat(paths.OwnerPath()); e != nil {
					t.Fatal("early marker release")
				}
				ack := &Ack{Protocol: IcarusProtocol, Blocked: state == "draining"}
				switch state {
				case "basalt":
					if strings.Contains(data, `"State":"off"`) {
						withdrawn = true
						break
					}
					lease, e := os.ReadFile(b.lease)
					if e != nil || !strings.Contains(string(lease), `"Model":"model:1"`) || !strings.Contains(data, `"State":"ready"`) {
						t.Fatal(string(lease), data, e)
					}
					ready = true
					if mode == "descendant" {
						b.verifyExit = func() error { return errUnverifiedExit }
					}
					switch mode {
					case "manual-off":
						off()
					case "gaming":
						sampler.sample.MiB = 500
					case "session":
						s.state = SessionUnknown
					default:
						s.state = SessionActive
					}
				case "draining":
					if _, e := os.Stat(b.lease); !os.IsNotExist(e) {
						t.Fatal("lease during drain")
					}
					if ready && b.cmd != nil {
						select {
						case <-b.done:
							t.Fatal("child stopped before drain")
						default:
						}
					}
					if mode == "handoff" && !drained {
						ack.Active = 1
					}
					drained = true
				case "paused":
					s.state = SessionActive
				}
				return ack, nil
			})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			err = w.Run(ctx)
			if ctx.Err() != nil {
				t.Fatal("stuck", err)
			}
			_, marker := os.Stat(paths.OwnerPath())
			if mode == "replacement" {
				lease, _ := os.ReadFile(b.lease)
				rec, _ := w.owner.Read()
				if err == nil || ready || rec == nil || rec.Generation != "successor" || string(lease) != `{"Generation":"successor"}` || !broker.stopped {
					t.Fatal("stale owner clobbered successor", err)
				}
				return
			}
			if mode == "lingering" || mode == "descendant" {
				if marker != nil || !errors.Is(err, errUnverifiedExit) {
					t.Fatal("released without proof", err)
				}
				return
			}
			if !os.IsNotExist(marker) || b.cmd != nil {
				t.Fatal("leaked marker or process", err)
			}
			switch mode {
			case "disabled", "unknown":
				if broker.started || ready {
					t.Fatal("unguarded startup")
				}
			case "alias", "occupied", "conflict", "unsupported", "loading-off", "timeout", "redirect":
				if ready || err == nil || !broker.stopped {
					t.Fatal("invalid startup", err)
				}
			default:
				if !ready || !withdrawn || !drained || !broker.drained || !broker.stopped || mode != "manual-off" && err != nil {
					t.Fatal("incomplete lifecycle", err)
				}
			}
		})
	}
}
