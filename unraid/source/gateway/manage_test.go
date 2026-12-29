package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type testPeer struct {
	method string
	params any
}

func (b *testPeer) rpc(_ context.Context, m string, p any) (json.RawMessage, error) {
	if m == "discovery:get-nodes" {
		return json.RawMessage(`{"nodes":[{"hostUuid":"valid","ipAddress":"192.168.2.34","trusted":true,"identityVerification":"pinned"},{"ipAddress":"192.168.2.59","hostUuid":"other","identityVerification":"unverified"}]}`), nil
	}
	b.method = m
	b.params = p
	return json.RawMessage("{}"), nil
}
func TestManagement(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	key := strings.Repeat("a", 40)
	if err := os.WriteFile(adminPath(), []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	nets, _ := parseNetworks("127.0.0.0/8,192.168.2.0/24")
	for _, tc := range []struct{ node, action, key, ip, origin, method string }{
		{"valid", "install", key, "127.0.0.1", "http://localhost:17840", "engine:remote-install"},
		{"valid", "get-settings", key, "127.0.0.1", "http://localhost:17840", "engine:get-settings"},
		{"other", "invite", key, "127.0.0.1", "http://localhost:17840", "cluster:invite-node"},
		{"other", "install", key, "127.0.0.1", "http://localhost:17840", ""},
		{"valid", "install", "inference", "127.0.0.1", "http://localhost:17840", ""},
		{"valid", "install", key, "192.168.2.2", "http://localhost:17840", ""},
		{"valid", "install", key, "127.0.0.1", "http://other", ""},
		{"valid", "shutdown", key, "127.0.0.1", "http://localhost:17840", ""},
	} {
		b := &testPeer{}
		r := httptest.NewRequest("POST", "http://localhost:17840/manage", strings.NewReader(`{"action":"`+tc.action+`","node":"`+tc.node+`","address":"192.168.2.59","engine":"ollama"}`))
		r.RemoteAddr = tc.ip + ":1000"
		r.Header.Set("Authorization", "Bearer "+tc.key)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		manage(w, r, b, nets, "inference")
		if b.method != tc.method || (w.Code == 200) != (tc.method != "") {
			t.Fatal(tc, w.Code, b.method)
		}
	}
}
func TestDirectHomeLAN(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	key := strings.Repeat("k", 40)
	if err := os.WriteFile(adminPath(), []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	nets, _ := parseNetworks("192.168.0.0/16,10.0.0.0/8")
	const origin = "http://192.168.2.4:17840"
	for _, c := range []struct {
		ip, origin, token, forward string
		code                       int
	}{
		{"192.168.2.59", origin, key, "", 200},
		{"192.168.3.59", origin, key, "", 403},
		{"10.0.0.5", origin, key, "", 403},
		{"192.168.2.59", origin, "inference", "", 401},
		{"192.168.2.59", "http://other", key, "", 403},
		{"192.168.2.59", origin, key, "192.168.2.3", 403},
	} {
		r := httptest.NewRequest("POST", origin+"/manage", strings.NewReader(`{"action":"invite","address":"192.168.2.59"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", c.origin)
		r.Header.Set("Authorization", "Bearer "+c.token)
		r.Header.Set("X-Forwarded-For", c.forward)
		r.RemoteAddr = c.ip + ":11111"
		w := httptest.NewRecorder()
		b := &testPeer{}
		manage(w, r, b, nets, "inference")
		if w.Code != c.code || (b.method == "cluster:invite-node") != (c.code == 200) {
			t.Fatal(w.Code, c)
		}
	}
}

func TestManualInvite(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	key := strings.Repeat("x", 40)
	if err := os.WriteFile(adminPath(), []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	nets, _ := parseNetworks("192.168.2.0/24")
	const origin = "http://192.168.2.4:17840"
	for _, addr := range []string{"192.168.2.40", "192.168.2.34", "192.168.2.4", "192.168.2.255", "192.168.3.99", "127.0.0.1", "bad"} {
		r := httptest.NewRequest("POST", origin+"/manage", strings.NewReader(`{"action":"invite","address":"`+addr+`"}`))
		r.RemoteAddr = "192.168.2.50:4444"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("Authorization", "Bearer "+key)
		b := &testPeer{}
		w := httptest.NewRecorder()
		manage(w, r, b, nets, "inference")
		if (b.method == "cluster:invite-node") != (addr == "192.168.2.40") {
			t.Fatal(addr, w.Code)
		}
	}
}
