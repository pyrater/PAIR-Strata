// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type testInventory string

func (i testInventory) rpc(context.Context, string, any) (json.RawMessage, error) {
	return json.RawMessage(i), nil
}
func TestWakePolicy(t *testing.T) {
	power.Lock()
	clear(power.last)
	power.Unlock()
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	rule := wakeRule{"02:11:22:33:44:55", []string{"m"}, true}
	cfg := wakeRules{"b": rule, "a": rule}
	b, _ := json.Marshal(cfg)
	saveJSON("wake", b)
	packet, err := magic(rule.MAC)
	if err != nil || len(packet) != 102 || !bytes.Equal(packet[:6], bytes.Repeat([]byte{255}, 6)) || !bytes.Equal(packet[6:], bytes.Repeat([]byte{2, 17, 34, 51, 68, 85}, 16)) {
		t.Fatal("magic")
	}
	for _, bad := range []string{"ff:ff:ff:ff:ff:ff", "00:00:00:00:00:00", "invalid"} {
		if _, e := magic(bad); e == nil {
			t.Fatal("invalid MAC")
		}
	}
	order := []string{"b", "a"}
	eligible := map[string]bool{"a": true, "b": true}
	if wakeTarget(cfg, order, eligible, inventory{}, "m") != "b" || wakeTarget(cfg, order, eligible, inventory{}, "other") != "" || wakeTarget(cfg, order, nil, inventory{}, "m") != "" {
		t.Fatal("eligibility")
	}
	d, ok := discover(context.Background(), testInventory(`{"nodes":[{"hostUuid":"a","identityVerification":"pinned","modelsByEngine":{"strata":["m"]}}]}`))
	if !ok || wakeTarget(cfg, order, eligible, d, "m") != "" {
		t.Fatal("already ready")
	}
	saveJSON("worker-pauses", []byte(fmt.Sprintf(`{"b":{"state":"paused","expires":%d}}`, time.Now().Unix()+100)))
	if wakeTarget(cfg, order, eligible, inventory{}, "m") != "a" {
		t.Fatal("paused worker")
	}
	n := 0
	send := func(string) error { n++; return nil }
	if wakeOnce("b", rule, send) == nil || wakeOnce("a", rule, send) != nil || wakeOnce("a", rule, send) != nil || n != 1 {
		t.Fatal("pause/cooldown")
	}
	raw := `{"model":"m","messages":[{"role":"user","content":"hello"}]}` + "  "
	r := httptest.NewRequest("POST", "/", strings.NewReader(raw))
	if peekModel(r) != "m" {
		t.Fatal("model")
	}
	data, _ := io.ReadAll(r.Body)
	if string(data) != raw {
		t.Fatal("request changed")
	}
}
func TestPerformance(t *testing.T) {
	admin := loginTest(t)
	perf.Buckets = make(map[int64]map[string]*totals)
	o := &observation{id: "final", started: time.Now().Add(-time.Second), sse: true, model: strings.Repeat("a", 64), affinity: true, retries: 1}
	o.parse([]byte(`data: {"choices":[{"delta":{"content":"secret"}}],"usage":{"prompt_tokens":20,"completion_tokens":5,"prompt_tokens_details":{"cached_tokens":12}},"timings":{"decode_tps":50}}`))
	o.record(true)
	bucket("expired", time.Now().Unix()-2700000)
	if err := persistPerformance(true); err != nil {
		t.Fatal(err)
	}
	perf.Buckets = nil
	loadPerformance()
	raw, _ := os.ReadFile(stateFile("performance"))
	if bytes.Contains(raw, []byte("secret")) || bytes.Contains(raw, []byte("expired")) {
		t.Fatal("history privacy/retention")
	}
	nets, _ := parseNetworks("127.0.0.1/32")
	h := dashboard(fake{}, &coreState{}, "api", nets, http.NotFoundHandler())
	for _, key := range []string{"api", admin} {
		r := httptest.NewRequest("GET", "/performance?range=1h", nil)
		r.RemoteAddr = "127.0.0.1:1000"
		r.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if key != admin {
			if w.Code != 401 {
				t.Fatal("admin only")
			}
			continue
		}
		for _, k := range []string{`"Cached":12`, `"Retries":1`, `"Decode":50`, `"Affinity":1`, `"Streams":1`} {
			if !strings.Contains(w.Body.String(), k) {
				t.Fatal(w.Body.String())
			}
		}
	}
}
