// SPDX-License-Identifier: Apache-2.0
//
// broker_test exercises the JSON-RPC stdio client and the ProcBroker startup args
// over an in-memory pipe, so the broker protocol is verified without a real broker.
package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// pipePair returns two connected io.ReadWriters (client side, server side).
func pipePair() (io.ReadWriter, io.ReadWriter) {
	a, b := net.Pipe()
	return struct{ io.Reader; io.Writer }{a, a}, struct{ io.Reader; io.Writer }{b, b}
}

func TestRPCClientCallCorrelatesResponse(t *testing.T) {
	clientSide, serverSide := pipePair()
	client := newRPCClient(clientSide)

	// Server reads the request and replies with a matching id.
	go func() {
		buf := make([]byte, 4096)
		n, _ := serverSide.Read(buf)
		var msg rpcMessage
		json.Unmarshal(buf[:n], &msg)
		result, _ := json.Marshal(map[string]any{"ok": true})
		reply := rpcMessage{JSONRPC: "2.0", ID: msg.ID, Result: result}
		data, _ := json.Marshal(reply)
		serverSide.Write(append(data, '\n'))
	}()

	result, err := client.Call("broker:status", nil)
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	var out map[string]any
	json.Unmarshal(result, &out)
	if out["ok"] != true {
		t.Fatalf("unexpected result: %v", out)
	}
}

func TestRPCClientPropagatesError(t *testing.T) {
	clientSide, serverSide := pipePair()
	client := newRPCClient(clientSide)
	go func() {
		buf := make([]byte, 4096)
		n, _ := serverSide.Read(buf)
		var msg rpcMessage
		json.Unmarshal(buf[:n], &msg)
		reply := rpcMessage{JSONRPC: "2.0", ID: msg.ID, Error: &rpcError{Code: -32001, Message: "engine operation failed"}}
		data, _ := json.Marshal(reply)
		serverSide.Write(append(data, '\n'))
	}()
	_, err := client.Call("engine:stop", map[string]any{"engine": "strata"})
	if err == nil {
		t.Fatal("expected error")
	}
	var rpcErr *rpcError
	if !asRPCError(err, &rpcErr) {
		t.Fatalf("expected rpcError, got %T", err)
	}
	if rpcErr.Code != -32001 {
		t.Fatalf("code = %d, want -32001", rpcErr.Code)
	}
}

func asRPCError(err error, target **rpcError) bool {
	if e, ok := err.(*rpcError); ok {
		*target = e
		return true
	}
	return false
}

func TestProcBrokerStartupArgs(t *testing.T) {
	b := &ProcBroker{
		Exe: "nvpair-ui-broker.exe",
		WorkerPaths: map[string]string{
			"--scanner-path":       "scanner.exe",
			"--node-info-path":     "nodeinfo.exe",
			"--proxy-path":         "proxy.exe",
			"--engine-manager-path": "engine.exe",
		},
	}
	args := b.startupArgs()
	joined := strings.Join(args, " ")
	for _, want := range []string{"--scanner-path scanner.exe", "--node-info-path nodeinfo.exe", "--proxy-path proxy.exe", "--engine-manager-path engine.exe"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %q", want, joined)
		}
	}
	// Unset paths are omitted.
	if strings.Contains(joined, "--scheduler-path") {
		t.Fatalf("unset path should be omitted: %q", joined)
	}
}

func TestProcBrokerStartTimesOut(t *testing.T) {
	// A command that starts but never answers the handshake, so Start times out.
	block := blockingCommand()
	b := &ProcBroker{
		ReadyTimeout: 200 * time.Millisecond,
		CmdOverride:  block,
	}
	err := b.Start(context.Background())
	if err == nil {
		t.Fatal("expected handshake timeout")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

// blockingCommand returns a command that runs but never writes a JSON-RPC reply.
func blockingCommand() func() *exec.Cmd {
	if runtime.GOOS == "windows" {
		return func() *exec.Cmd { return exec.Command("cmd", "/c", "pause") }
	}
	return func() *exec.Cmd { return exec.Command("sleep", "30") }
}