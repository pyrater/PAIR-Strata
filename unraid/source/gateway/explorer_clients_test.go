// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestClientLifecycle(t *testing.T) {
	resetExplorer(t)
	admin, a, b := rand.Text()+rand.Text(), rand.Text()+rand.Text(), rand.Text()+rand.Text()
	if err := os.WriteFile(adminPath(), []byte(admin), 0600); err != nil {
		t.Fatal(err)
	}
	nets, _ := parseNetworks("127.0.0.1/32")
	boot := func() http.Handler {
		s, g := newTestGateway(t, sseUpstream([]string{`{"usage":{"prompt_tokens":7,"completion_tokens":3}}`}, "model 0 false"))
		return dashboard(fake{}, s, goodKey, nets, g)
	}
	h := boot()
	api := func(token, path, body string, code int) string {
		t.Helper()
		r := historyRequest("/explorer/api/"+path, body)
		if code == 403 {
			r.Header.Set("Origin", "https://other.invalid")
		}
		r.Header.Set("Authorization", "Bearer "+token)
		out := checkHistoryHTTP(t, h, r, code)
		for _, secret := range []string{a, b, admin, goodKey, digest(a), digest(b)} {
			if strings.Contains(out, secret) {
				t.Fatal("credential exposed")
			}
		}
		return out
	}
	add := func(name, key string) string { return `{"action":"addKey","name":"` + name + `","key":"` + key + `"}` }
	api(goodKey, "clients", "", 401)
	api(admin, "clients", add("Alpha", a), 403)
	for _, v := range []string{goodKey, admin, "short", strings.Repeat("x", 48), strings.Repeat("0123456789abcdef", 4)} {
		api(admin, "clients", add("Invalid", v), 400)
	}
	var config struct {
		Keys    []struct{ ID, Name string }
		Aliases []struct{ ClientID, Name string }
	}
	if json.Unmarshal([]byte(api(admin, "clients", add("Alpha", a), 200)), &config) != nil || len(config.Keys) != 1 || config.Keys[0].ID == "" {
		t.Fatal("missing new key")
	}
	id := config.Keys[0].ID
	api(admin, "clients", add("Other", a), 400)
	api(admin, "clients", add("Beta", b), 200)
	raw, err := os.ReadFile(stateFile(clientFile))
	if err != nil || !privatePath(stateFile(clientFile), false) || strings.Contains(string(raw), a) || strings.Contains(string(raw), b) {
		t.Fatal("registry must be private and verifier-only")
	}
	if json.Unmarshal([]byte(api(admin, "clients", "", 200)), &config) != nil || len(config.Keys) != 2 || config.Aliases == nil {
		t.Fatal("invalid public client configuration")
	}
	api(a, "clients", "", 401)
	api(a, "clients", add("Other", rand.Text()+rand.Text()), 401)
	api(b, "requests", "", 401)
	r := historyRequest("/v1/models", "")
	r.Header.Del("Authorization")
	r.Header.Set("X-Api-Key", a)
	if explorer.registry.authenticate(r).Name != "Alpha" || isAdmin(r, goodKey) {
		t.Fatal("X-Api-Key scope")
	}
	chat := func(token, app string, want int) {
		t.Helper()
		w := postChat(h, chatRequest("m", 2), map[string]string{"Authorization": "Bearer " + token, "X-Pair-App": app, "X-Forwarded-For": "192.0.2.1", "X-Pair-User": "fake", "X-Pair-Key-Name": "fake"})
		if w.Code != want {
			t.Fatalf("chat got %d want %d", w.Code, want)
		}
	}
	chat(a, "cli", 200)
	chat(b, "cli", 200)
	h = boot()
	chat(a, "cli", 200)
	chat(a, "studio", 200)
	chat(goodKey, a, 200)
	if w := postChat(h, chatRequest("m", 2), map[string]string{"Authorization": "Bearer " + a, "X-Pair-Trace": a, "X-Pair-Purpose": "test " + a}); w.Code != 200 {
		t.Fatal("trace request failed")
	}
	drainExplorer(t)
	var usage struct {
		Rows []struct {
			ClientID, KeyName, Key, SourceIP, AppID, UserName string
			LastActive                                        int64
			Tokens, Requests                                  int
			Trend                                             []struct {
				At               int64
				Tokens, Requests int
			}
		}
	}
	read := func() {
		t.Helper()
		if json.Unmarshal([]byte(api(admin, "usage?group=client&range=all", "", 200)), &usage) != nil || len(usage.Rows) != 5 {
			t.Fatal("same-IP groups")
		}
	}
	read()
	ids := map[string]bool{}
	for _, r := range usage.Rows {
		if r.ClientID == "" || ids[r.ClientID] || r.SourceIP != "127.0.0.1" || r.UserName != "" || r.LastActive == 0 || r.Tokens != 10*r.Requests || len(r.Trend) == 0 {
			t.Fatalf("bad attribution %+v", r)
		}
		ids[r.ClientID] = true
	}
	top := usage.Rows[0]
	if top.AppID != "cli" || top.KeyName != "Alpha" || top.Requests != 2 {
		t.Fatal("wrong grouping")
	}
	alias := func(name string) string {
		return `{"action":"alias","clientId":"` + top.ClientID + `","name":"` + name + `"}`
	}
	api(admin, "clients", alias("ZZZ Desk"), 200)
	for _, filter := range []string{`{"sort":"client","order":"desc"}`, `{"clientId":"` + top.ClientID + `"}`, `{"text":"zzz desk"}`} {
		var page struct{ Requests []explorerRecord }
		if json.Unmarshal([]byte(api(admin, "search?range=all&limit=1", filter, 200)), &page) != nil || len(page.Requests) != 1 || page.Requests[0].ClientID != top.ClientID {
			t.Errorf("alias selection failed: %s", filter)
		}
	}
	api(admin, "clients", alias("Desk"), 200)
	h = boot()
	read()
	if usage.Rows[0].Key != "Desk" {
		t.Fatal("alias not persistent")
	}
	for _, path := range []string{"requests?range=all", "export?range=all"} {
		out := api(admin, path, "", 200)
		if !strings.Contains(out, top.ClientID) || !strings.Contains(out, `"client":"Desk"`) || strings.Contains(out, "fake") {
			t.Fatal("history attribution", path)
		}
	}
	api(admin, "clients", alias(""), 200)
	read()
	if usage.Rows[0].Key == "Desk" {
		t.Fatal("alias not removed")
	}
	for _, level := range []string{"basic", "off"} {
		api(admin, "settings", `{"level":"`+level+`","retentionDays":0}`, 200)
		reloadPolicyStore()
		h = boot()
		before := len(explorer.index)
		chat(a, "quiet-app", 200)
		drainExplorer(t)
		if len(explorer.index) != before || strings.Contains(api(admin, "export?range=all", "", 200), "quiet-app") {
			t.Fatal("named key bypassed logging policy", level)
		}
	}
	t.Setenv("PAIR_EXPLORER", "0")
	api(admin, "clients", `{"action":"revokeKey","id":"`+id+`"}`, 200)
	chat(a, "cli", 401)
	h = boot()
	chat(a, "cli", 401)
	chat(b, "cli", 200)
	chat(goodKey, "cli", 200)
	if err := os.Chmod(stateFile(clientFile), 0644); err != nil {
		t.Fatal(err)
	}
	h = boot()
	chat(b, "cli", 401)
	chat(goodKey, "cli", 200)
	api(admin, "clients", "", 503)
}

func TestClientLegacyTrend(t *testing.T) {
	resetExplorer(t)
	for _, r := range []*explorerRecord{
		{ID: "later", At: 172800, EndAt: 172899, Input: 4, Output: 3},
		{ID: "first", At: 86400, Input: 1},
		{ID: "second", At: 86405, Output: 2},
	} {
		r.Level = "detailed" // metadata-only fixture with legacy client fields
		r.Client = "127.0.0.1"
		if err := persistExchange(r); err != nil {
			t.Fatal(err)
		}
	}
	explorer = newExplorerStore()
	explorerLoad()
	rows, err := explorerUsage(0, "client")
	if err != nil || len(rows) != 1 {
		t.Fatal("legacy reload", err)
	}
	r := rows[0]
	if r.ClientID != "127.0.0.1" || r.SourceIP != r.ClientID || r.LastActive != 172899 || r.Tokens != 10 || !slices.Equal(r.Trend, []clientBucket{{86400, 2, 3}, {172800, 1, 7}}) {
		t.Fatal("legacy attribution or buckets", r.clientUsage)
	}
}
