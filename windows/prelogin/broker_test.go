// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"nvpair-shared/jsonrpc"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A separate process using the pinned service codec, not rpcClient or its
// structs. Transcript from nvpair-ui-broker/broker.go Run and dispatch,
// nvpair-engine-manager/manager.go and shared/enginesettings/settings.go.
func TestWirePeer(t *testing.T) {
	mode := os.Getenv("PAIR_TEST_PEER")
	if mode == "" {
		return
	}
	c := jsonrpc.NewCodec(struct {
		io.Reader
		io.Writer
	}{os.Stdin, os.Stdout})
	if mode == "silent" {
		io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
	c.Notify("engine:ready", map[string]string{"version": "dev"})
	c.Notify("app:ready", map[string]string{"version": "dev"})
	const inventory = `{"engines":[{"engine":"strata","running":true,"installed":true,"enabled":true,"manual_off":false},{"engine":"ollama","installed":true,"enabled":true,"manual_off":true}]}`
	for _, step := range []struct{ method, reply string }{
		{"engine:get-installed", inventory}, {"engine:get-installed", inventory},
		{"engine:get-settings", `{"adopted":false}`}, {"engine:stop", `{"engine":"strata","running":false,"enabled":false}`},
		{"engine:get-installed", `{"engines":[{"engine":"ollama","installed":true,"enabled":true,"manual_off":true},{"engine":"strata","installed":true,"enabled":false,"manual_off":false}]}`},
		{"engine:get-settings", `{"adopted":false}`}, {"engine:start", `{"engine":"strata","enabled":true}`},
		{"workloads:get-initial", `{"workloads":[{"state":"running"}]}`}, {"workloads:get-initial", `{"workloads":[{"state":"completed"},{"state":"cancelled"}]}`}, {"shutdown", "null"},
	} {
		req, err := c.Read()
		if err != nil || !req.IsRequest() || req.Method != step.method {
			os.Exit(2)
		}
		if mode == "error" {
			c.RespondError(req.ID, -32001, "unavailable")
			io.Copy(io.Discard, os.Stdin)
			os.Exit(0)
		}
		if req.Method == "engine:start" || req.Method == "engine:stop" {
			var p struct {
				Engine    string
				Automatic bool
			}
			if json.Unmarshal(req.Params, &p) != nil || p.Engine != "strata" || !p.Automatic {
				os.Exit(3)
			}
		}
		if c.Respond(req.ID, json.RawMessage(step.reply)) != nil {
			os.Exit(4)
		}
	}
	os.Exit(0)
}
func fixture(mode string) (*ProcBroker, *exec.Cmd) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestWirePeer$")
	cmd.Env = append(os.Environ(), "PAIR_TEST_PEER="+mode)
	return &ProcBroker{CmdOverride: func() *exec.Cmd { return cmd }, ReadyTimeout: 3 * time.Second}, cmd
}
func TestBroker_PinnedWireLifecycle(t *testing.T) {
	b, _ := fixture("normal")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	defer b.Stop(ctx)
	for _, fn := range []func(context.Context) error{b.Start, b.PauseAll, b.ResumeAll, b.Drain, b.Stop} {
		if err := fn(ctx); err != nil {
			t.Fatal(err)
		}
	}
}
func TestBroker_ReapsFailedHandshake(t *testing.T) {
	for _, mode := range []string{"silent", "error", "cancel"} {
		b, cmd := fixture(mode)
		ctx, cancel := context.WithCancel(context.Background())
		if mode == "cancel" {
			cancel()
		}
		if mode == "silent" {
			b.ReadyTimeout = 100 * time.Millisecond
		}
		err := b.Start(ctx)
		cancel()
		if err == nil || cmd.ProcessState == nil || b.cmd != nil || b.Ready() {
			t.Fatalf("%s: %v, %v", mode, err, cmd.ProcessState)
		}
		if mode == "silent" && !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
		if mode == "error" && !strings.Contains(err.Error(), "-32001") {
			t.Fatal(err)
		}
	}
}
func TestPackagedBroker_MatchesPinnedFlags(t *testing.T) {
	p := &Paths{Resources: "resources", Cluster: "identity"}
	b := packagedBroker(p)
	args := b.startupArgs()
	if b.Exe != filepath.Join("resources", "cli-bin", "nvpair-ui-broker.exe") || len(args) != 22 || args[1] != "identity" {
		t.Fatal(b.Exe, args)
	}
	src, err := os.ReadFile("../../upstream/services/nvpair-ui-broker/main.go")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(args); i += 2 {
		if !strings.Contains(string(src), `flag.String("`+strings.TrimPrefix(args[i], "--")+`",`) {
			t.Fatal(args[i])
		}
		if i > 0 && filepath.Dir(args[i+1]) != filepath.Dir(b.Exe) {
			t.Fatal(args[i+1])
		}
	}
}
