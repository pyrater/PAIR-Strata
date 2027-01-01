// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const qaAdmin = "synthetic-history-admin-not-a-real-key"
const qaOrigin = "http://127.0.0.1:17840"

func historyDashboard(t *testing.T, next http.Handler) http.Handler {
	t.Helper()
	if err := os.WriteFile(adminPath(), []byte(qaAdmin), 0600); err != nil {
		t.Fatal(err)
	}
	nets, err := parseNetworks("127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	return dashboard(fake{}, &coreState{}, goodKey, nets, next)
}

func checkHistoryHTTP(t *testing.T, h http.Handler, r *http.Request, want int) string {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("%s %s: status %d want %d, cache %q, JSON %t", r.Method, r.URL.Path, w.Code, want, w.Header().Get("Cache-Control"), json.Valid(w.Body.Bytes()))
	}
	return w.Body.String()
}

func historyRequest(path, body string) *http.Request {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = "127.0.0.1:17840"
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Authorization", "Bearer "+qaAdmin)
	r.Header.Set("Origin", qaOrigin)
	r.Header.Set("Content-Type", "application/json")
	return r
}

func TestExplorerPrivacyPollingAndLogs(t *testing.T) {
	resetExplorer(t)
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(old) })
	_, gw := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"reply-canary"}}],"token":"output-secret-canary"}`}, "model 0 false"))
	h := historyDashboard(t, gw)
	const body = `{"model":"model","messages":[{"role":"user","content":"prompt-canary"}],"stream":true,"api_key":"input-secret-canary"}`
	if w := postChat(h, []byte(body), map[string]string{"Cookie": "sid=cookie-canary", "X-Api-Key": "header-canary"}); w.Code != 200 || !strings.Contains(w.Body.String(), "reply-canary") {
		t.Fatal("missing synthetic response", w.Code)
	}
	explorerFlush()
	export := checkHistoryHTTP(t, h, historyRequest("/explorer/api/export?range=all", ""), 200)
	secrets := []string{goodKey, qaAdmin, "cookie-canary", "header-canary", "input-secret-canary", "output-secret-canary"}
	for _, s := range secrets {
		if strings.Contains(export, s) {
			t.Fatal("credential in export")
		}
	}
	for _, s := range []string{"prompt-canary", "reply-canary", "[redacted]"} {
		if !strings.Contains(export, s) {
			t.Fatalf("missing export control %s", s)
		}
	}
	check := func(label, text string) {
		t.Helper()
		for _, s := range append(secrets, "prompt-canary", "reply-canary") {
			if strings.Contains(text, s) {
				t.Fatalf("private content in %s", label)
			}
		}
	}
	for _, path := range []string{"/overview", "/performance?range=1h", "/explorer/api/health", "/explorer/api/usage?range=all", "/explorer/api/requests?range=all"} {
		check(path, checkHistoryHTTP(t, h, historyRequest(path, ""), 200))
	}
	check("gateway standard log", logs.String())
}

func TestExplorerPrivacyBrowserPolicy(t *testing.T) {
	resetExplorer(t)
	h := historyDashboard(t, http.NotFoundHandler())
	const cookie = "synthetic-session"
	const api = browserPath + "explorer/api/"
	browser := func(route, body string) *http.Request {
		r := historyRequest(api+route, body)
		r.Header.Del("Authorization")
		r.Header.Set("X-Pair-WebUI", "1")
		r.AddCookie(&http.Cookie{Name: "pair_browser", Value: cookie})
		return r
	}
	id := sessionID(browser("health", ""), qaAdmin, cookie)
	session := func(expiry int64) {
		t.Helper()
		if err := (browserLogin{Sessions: map[string]int64{id: expiry}}).save(); err != nil {
			t.Fatal(err)
		}
	}
	session(time.Now().Add(time.Minute).Unix())
	checkHistoryHTTP(t, h, browser("export", ""), 200)
	r := browser("export", "")
	r.Header.Del("X-Pair-WebUI")
	checkHistoryHTTP(t, h, r, 403)
	r = historyRequest("/explorer/api/export", "")
	r.RemoteAddr = "192.0.2.1:1234"
	checkHistoryHTTP(t, h, r, 403)
	checkHistoryHTTP(t, h, browser("settings", ""), 200)
	for _, route := range []string{"delete", "replay", "search", "settings"} {
		for _, header := range []string{"Origin", "Content-Type"} {
			r := browser(route, `{}`)
			r.Header.Del(header)
			checkHistoryHTTP(t, h, r, 403)
		}
		r := browser(route, `{}`)
		r.Header.Set("Origin", "https://other.invalid")
		checkHistoryHTTP(t, h, r, 403)
		want := 400
		if route == "search" {
			want = 200
		}
		checkHistoryHTTP(t, h, browser(route, `{}`), want)
	}
	session(time.Now().Add(-time.Minute).Unix())
	checkHistoryHTTP(t, h, browser("export", ""), 401)
}

func TestExplorerPrivacyRecordModes(t *testing.T) {
	resetExplorer(t)
	h := historyDashboard(t, http.NotFoundHandler())
	explorerEnqueue(&explorerRecord{ID: "private", Request: "private-canary", At: time.Now().Unix()})
	explorerFlush()
	file := filepath.Join(explorerDir(), "private.pair")
	for path, mode := range map[string]os.FileMode{explorerDir(): 0700, file: 0600} {
		st, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != mode || !privatePath(path, path == explorerDir()) {
			t.Fatalf("unexpected ownership/type or mode %o", st.Mode())
		}
	}
	const detail = "/explorer/api/requests/private"
	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(checkHistoryHTTP(t, h, historyRequest(detail, ""), 503), "private-canary") {
		t.Fatal("payload on read error")
	}
	explorer = newExplorerStore()
	explorerLoad()
	if explorerHealthReport().Bad != 1 {
		t.Fatal("unsafe record not reported")
	}
	checkHistoryHTTP(t, h, historyRequest(detail, ""), 404)
	if err := os.Chmod(file, 0600); err != nil {
		t.Fatal(err)
	}
	explorer = newExplorerStore()
	explorerLoad()
	if !strings.Contains(checkHistoryHTTP(t, h, historyRequest(detail, ""), 200), "private-canary") {
		t.Fatal("record not recovered")
	}
}

func TestExplorerPrivacyOldRecordDeletion(t *testing.T) {
	resetExplorer(t)
	h := historyDashboard(t, http.NotFoundHandler())
	// One more than the former 512-record window. No inference or concurrent load.
	const count = 513
	for i := 0; i < count; i++ {
		explorerEnqueue(&explorerRecord{ID: fmt.Sprintf("qa-%03d", i), At: int64(i + 1), Started: int64(i + 1), Request: fmt.Sprintf("unique-prompt-%03d", i), Response: fmt.Sprintf("unique-reply-%03d", i)})
		if i%64 == 63 {
			explorerFlush()
		}
	}
	explorerFlush()
	reload := func(want int) {
		t.Helper()
		explorer = newExplorerStore()
		explorerLoad()
		if len(explorer.index) != want || explorerHealthReport().Bad != 0 {
			t.Fatalf("loaded %d want %d; bad %d", len(explorer.index), want, explorerHealthReport().Bad)
		}
	}
	api := func(route, body string, want int) string {
		t.Helper()
		return checkHistoryHTTP(t, h, historyRequest("/explorer/api/"+route, body), want)
	}
	search := func(want int) {
		t.Helper()
		var result struct {
			Total    int
			Requests []explorerRecord
		}
		raw := api("search?range=all", `{"text":"unique-prompt-000"}`, 200)
		if json.Unmarshal([]byte(raw), &result) != nil || result.Total != want || len(result.Requests) != want || (want == 1 && result.Requests[0].ID != "qa-000") || strings.Contains(raw, "unique-prompt-") {
			t.Fatal("unexpected search result")
		}
	}
	reload(count)
	search(1)
	if !strings.Contains(api("requests/qa-000", "", 200), "unique-reply-000") {
		t.Fatal("old reply missing")
	}
	api("delete", `{"id":"qa-000","confirm":"qa-001"}`, 400)
	search(1)
	api("delete", `{"id":"qa-000","confirm":"qa-000"}`, 200)
	if _, err := os.Lstat(filepath.Join(explorerDir(), "qa-000.pair")); !os.IsNotExist(err) {
		t.Fatal("record file not removed", err)
	}
	reload(count - 1)
	search(0)
	api("requests/qa-000", "", 404)
	if !strings.Contains(api("requests/qa-001", "", 200), "unique-reply-001") {
		t.Fatal("neighbor lost")
	}
}
