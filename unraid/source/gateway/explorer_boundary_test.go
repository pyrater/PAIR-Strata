// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bufio"
	"bytes"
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

func TestExplorerCatalogOriginalAndCredentials(t *testing.T) {
	resetExplorer(t)
	t.Setenv("PAIR_UNIFIED", "1")
	_, h := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"hello"}}]}`}, strings.Repeat("d", 64)+" 0 false"))
	body := `{ "model":"pair/strata/literal", "stream":true, "messages":[] }`
	w := postChat(h, []byte(body), nil)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	explorerFlush()
	rows, n, _ := explorerSearch(explorerQuery{})
	if n != 1 || rows[0].Request != body || rows[0].Model != "literal" || rows[0].Route != "strata" {
		t.Fatal("alias or raw body lost")
	}
	secret := `{"model":"test","api_key":"synthetic-key","messages":[{"role":"user","content":"Bearer abc-secret"}]}`
	postChat(h, []byte(secret), nil)
	explorerFlush()
	rows, n, _ = explorerSearch(explorerQuery{})
	if n != 2 || !rows[0].Incomplete || strings.Contains(rows[0].Request, "synthetic-key") || strings.Contains(rows[0].Request, "abc-secret") {
		t.Fatal("unredacted credentials")
	}
}

func TestExplorerFirstDeltaCrossesProxy(t *testing.T) {
	resetExplorer(t)
	release := make(chan struct{})
	const first = "data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n"
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, first+"\n")
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	s := httptest.NewServer(h)
	defer s.Close()
	req, _ := http.NewRequest("POST", s.URL+"/v1/chat/completions", strings.NewReader(`{"stream":true}`))
	req.Header.Set("Authorization", "Bearer "+goodKey)
	client := s.Client()
	client.Timeout = 3 * time.Second
	res, e := client.Do(req)
	if e != nil {
		close(release)
		t.Fatal(e)
	}
	defer res.Body.Close()
	b := bufio.NewReader(res.Body)
	line, e := b.ReadString('\n')
	close(release)
	if e != nil || line != first {
		t.Fatal("no early delta", e)
	}
	tail, e := io.ReadAll(b)
	if e != nil {
		t.Fatal(e)
	}
	explorerFlush()
	rows, n, _ := explorerSearch(explorerQuery{})
	if n != 1 || rows[0].Response != line+string(tail) {
		t.Fatal("wire mismatch")
	}
}
func TestExplorerPrivateSurface(t *testing.T) {
	resetExplorer(t)
	admin := strings.Repeat("z", 42)
	if e := os.WriteFile(adminPath(), []byte(admin), 0600); e != nil {
		t.Fatal(e)
	}
	nets, _ := parseNetworks("127.0.0.1/32")
	_, gw := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"tool_calls":[{"id":"abc"}]}}]}`}, "model 0 false"))
	h := dashboard(fake{}, &coreState{}, goodKey, nets, gw)
	const body = `{"messages":[{"role":"tool","content":"secret-synthetic-result"}],"stream":true,"model":"model"}`
	postChat(h, []byte(body), map[string]string{"Authorization": "Bearer wrong"})
	postChat(h, []byte(body), nil)
	explorerFlush()
	rows, n, _ := explorerSearch(explorerQuery{})
	if n != 1 || rows[0].Request != body || !strings.Contains(rows[0].Response, "tool_calls") {
		t.Fatal("unexpected capture", n)
	}
	id := rows[0].ID
	api := func(path, key, origin, body string, want int) []byte {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "http://127.0.0.1:17840/explorer/api/"+path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: got %d want %d", path, w.Code, want)
		}
		return w.Body.Bytes()
	}
	for _, path := range []string{"requests", "health", "usage", "export", "requests/" + id} {
		api(path, goodKey, "", "", 401)
	}
	if bytes.Contains(api("requests", admin, "", "", 200), []byte("secret-synthetic-result")) {
		t.Fatal("payload in list")
	}
	raw := api("export", admin, "", "", 200)
	if !json.Valid(raw) || !bytes.Contains(raw, []byte("secret-synthetic-result")) || bytes.Contains(raw, []byte(goodKey)) {
		t.Fatal("unsafe export")
	}
	const origin = "http://127.0.0.1:17840"
	action := fmt.Sprintf(`{"id":%q,"confirm":%q}`, id, id)
	for _, path := range []string{"delete", "replay"} {
		api(path, admin, "http://invalid", action, 403)
		api(path, admin, origin, `{"id":"abc"}`, 400)
	}
	api("delete", admin, origin, action, 200)
	explorer = newExplorerStore()
	explorerLoad()
	api("requests/"+id, admin, "", "", 404)
	os.WriteFile(explorerDir()+"/bad.pair", []byte("bad"), 0600)
	explorer = newExplorerStore()
	explorerLoad()
	if explorerHealthReport().Bad != 1 {
		t.Fatal("unreported damage")
	}
	os.Chmod(explorerDir(), 0755)
	api("export", admin, "", "", 503)
}
func TestExplorerLargeResponseAndSlowWriter(t *testing.T) {
	resetExplorer(t)
	body := strings.Repeat("a", 17<<20)
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.Copy(io.Discard, r.Body); io.WriteString(w, body) }))
	explorer.writer.Lock()
	w := postChat(h, chatRequest("big", 50), nil)
	explorer.writer.Unlock()
	if w.Code != 200 || explorerBudgetUsed.Load() < int64(len(body)) {
		t.Fatal("not budgeted through persistence")
	}
	explorerFlush()
	rows, n, e := explorerSearch(explorerQuery{})
	if e != nil || n != 1 || rows[0].Response != body || rows[0].Incomplete {
		t.Fatal("large response", e, n)
	}
}
