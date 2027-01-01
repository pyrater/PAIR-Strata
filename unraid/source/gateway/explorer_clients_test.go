// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, "/explorer/api/"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Host = "localhost:8080"
		r.Header.Set("Origin", "http://"+r.Host)
		if code == 403 {
			r.Header.Set("Origin", "https://other.invalid")
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		out := w.Body.String()
		if w.Code != code {
			t.Fatalf("%s got %d want %d", path, w.Code, code)
		}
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
	for _, v := range []string{goodKey, admin, "short", strings.Repeat("x", 48)} {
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
	api(a, "clients", "", 401)
	api(a, "clients", add("Other", rand.Text()+rand.Text()), 401)
	api(b, "requests", "", 401)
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
		if json.Unmarshal([]byte(api(admin, "usage?group=client&range=all", "", 200)), &usage) != nil || len(usage.Rows) != 4 {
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
	api(admin, "clients", `{"action":"revokeKey","id":"`+id+`"}`, 200)
	chat(a, "cli", 401)
	h = boot()
	chat(a, "cli", 401)
	chat(b, "cli", 200)
	chat(goodKey, "cli", 200)
}
