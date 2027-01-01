// SPDX-License-Identifier: Apache-2.0
//
// icarus_test exercises the worker-link reply parsing and protocol validation.
package main

import (
	"strings"
	"testing"
)

func TestParseAckValid(t *testing.T) {
	ack, err := parseAck([]byte(`{"protocol":"icarus-pause-1","active":2,"blocked":false,"resume":true}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if ack.Protocol != IcarusProtocol {
		t.Fatalf("protocol = %q", ack.Protocol)
	}
	if ack.Active != 2 || !ack.Resume {
		t.Fatalf("unexpected ack: %+v", ack)
	}
}

func TestParseAckWrongProtocol(t *testing.T) {
	_, err := parseAck([]byte(`{"protocol":"other-1","active":0}`))
	if err == nil {
		t.Fatal("expected protocol mismatch error")
	}
	if !strings.Contains(err.Error(), "unexpected protocol") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseAckEmpty(t *testing.T) {
	_, err := parseAck([]byte("  "))
	if err == nil {
		t.Fatal("expected empty reply error")
	}
}

func TestParseAckInvalidJSON(t *testing.T) {
	_, err := parseAck([]byte(`{not json`))
	if err == nil {
		t.Fatal("expected parse error")
	}
}

func TestExecIcarusMissingExe(t *testing.T) {
	e := &ExecIcarus{LinkExe: "", ClusterDir: "/tmp"}
	_, err := e.Announce("ready", "test", "{}")
	if err == nil {
		t.Fatal("expected missing exe error")
	}
}