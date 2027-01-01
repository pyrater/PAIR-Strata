// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const settingsURL = "/explorer/api/settings"

func policyFixture(t *testing.T) http.Handler {
	t.Helper()
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	t.Setenv("PAIR_EXPLORER", "")
	reloadPolicyStore()
	t.Cleanup(func() { explorer = newExplorerStore() })
	_, gw := newTestGateway(t, sseUpstream([]string{`{"token":"output-secret","result":"reply` + strings.Repeat("x", 600) + `reply-tail"}`}, "m 0 false"))
	return historyDashboard(t, gw)
}
func reloadPolicyStore() { explorer = newExplorerStore(); explorerLoad() }
func policyHTTP(t *testing.T, h http.Handler, body string, want int) string {
	t.Helper()
	return checkHistoryHTTP(t, h, historyRequest(settingsURL, body), want)
}
func TestLoggingPolicyLevels(t *testing.T) {
	for _, level := range []string{"detailed", "off", "basic", "debug", "full"} {
		t.Run(level, func(t *testing.T) {
			h := policyFixture(t)
			if level != "detailed" {
				policyHTTP(t, h, `{"level":"`+level+`","retentionDays":0,"confirmFull":true}`, 200)
				reloadPolicyStore()
			}
			got := policyHTTP(t, h, "", 200)
			if !strings.Contains(got, `"level":"`+level+`"`) || !strings.Contains(got, `"locked":false`) || !strings.Contains(got, `"retentionDays":0`) {
				t.Fatal(got)
			}
			body := `{"model":"m","api_key":"input-secret","prompt":"hello` + strings.Repeat("y", 600) + `prompt-tail"}`
			count := func() int {
				perf.Lock()
				defer perf.Unlock()
				n := 0
				for _, b := range perf.Buckets {
					for _, v := range b {
						n += v.Requests + v.Failures
					}
				}
				return n
			}
			before := count()
			if w := postChat(h, []byte(body), nil); w.Code != 200 || !strings.Contains(w.Body.String(), "reply-tail") {
				t.Fatal(w.Code)
			}
			if (count() == before) != (level == "off") {
				t.Fatal("legacy performance mismatch")
			}
			if level == "detailed" && explorerBudgetUsed.Load() != 0 {
				t.Fatal("buffered content")
			}
			explorerFlush()
			reloadPolicyStore()
			files, _ := filepath.Glob(filepath.Join(explorerDir(), "*.pair"))
			if level == "off" || level == "basic" {
				if len(files) != 0 || len(explorer.index) != 0 {
					t.Fatal("stored history")
				}
				return
			}
			if len(files) != 1 {
				t.Fatal(files)
			}
			f, e := os.Open(files[0])
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			b := bufio.NewReader(f)
			line, e := b.ReadString('\n')
			if e != nil {
				t.Fatal(e)
			}
			z, e := gzip.NewReader(b)
			if e != nil {
				t.Fatal(e)
			}
			defer z.Close()
			p, e := io.ReadAll(z)
			if e != nil {
				t.Fatal(e)
			}
			export := checkHistoryHTTP(t, h, historyRequest("/explorer/api/export?range=all", ""), 200)
			all := line + string(p) + export
			if strings.Contains(all, "-secret") || !strings.Contains(export, `"level":"`+level+`"`) {
				t.Fatal("credential or missing level")
			}
			if level != "full" && (len(p) != 0 || strings.Contains(all, "-tail") || strings.Contains(export, `"request":`) || strings.Contains(export, `"response":`)) {
				t.Fatal("retained payload")
			}
			if (level == "debug") != (strings.Contains(export, `"requestPreview":`) && strings.Contains(export, `"responsePreview":`)) {
				t.Fatal("preview mismatch")
			}
			if (level != "detailed") != strings.Contains(all, "hello") || (level != "detailed") != strings.Contains(all, "reply") {
				t.Fatal("missing or unexpected content")
			}
			if level == "full" && (!strings.Contains(export, "prompt-tail") || !strings.Contains(export, "reply-tail")) {
				t.Fatal("lost full content")
			}
		})
	}
}
func TestLoggingPolicyGuards(t *testing.T) {
	h := policyFixture(t)
	const full = `{"level":"full","retentionDays":0,"confirmFull":true}`
	for _, body := range []string{"", full} {
		r := historyRequest("/explorer/api/settings", body)
		r.Header.Set("Authorization", "Bearer "+goodKey)
		checkHistoryHTTP(t, h, r, 401)
	}
	r := historyRequest(settingsURL, full)
	r.Header.Set("Origin", "https://invalid")
	checkHistoryHTTP(t, h, r, 403)
	for _, body := range []string{`{"level":"full","retentionDays":0}`, `{"level":"basic","retentionDays":-1}`, `{"level":"unknown","retentionDays":0}`, full + `{}`, `{"level":"off"}`} {
		policyHTTP(t, h, body, 400)
	}
	policyHTTP(t, h, full, 200)
	path := filepath.Join(explorerDir(), "settings.json")
	if !privatePath(path, false) {
		t.Fatal("unsafe settings")
	}
	t.Setenv("PAIR_EXPLORER", "0")
	reloadPolicyStore()
	if got := policyHTTP(t, h, "", 200); !strings.Contains(got, `"locked":true`) || !strings.Contains(got, `"level":"off"`) {
		t.Fatal(got)
	}
	policyHTTP(t, h, full, 403)
	t.Setenv("PAIR_EXPLORER", "")
	if e := os.Chmod(path, 0644); e != nil {
		t.Fatal(e)
	}
	reloadPolicyStore()
	policyHTTP(t, h, full, 503)
	postChat(h, chatRequest("m", 40), nil)
	explorerFlush()
	if len(explorer.index) > 0 {
		t.Fatal("unsafe policy enabled capture")
	}
}
func TestLoggingPolicyTransition(t *testing.T) {
	h := policyFixture(t)
	t.Setenv("PAIR_BUFFER_CHAT", "1")
	const full = `{"level":"full","retentionDays":0,"confirmFull":true}`
	policyHTTP(t, h, full, 200)
	postChat(h, chatRequest("m", 400), nil)
	if len(explorer.queue) != 1 {
		t.Fatal("missing queued control")
	}
	_, c := beginCapture(historyRequest("/v1/chat/completions", "{}"))
	c.rec.ID = "during"
	c.retainUpload([]byte("{}"))
	policyHTTP(t, h, `{"level":"off","retentionDays":0}`, 200)
	policyHTTP(t, h, full, 200)
	c.finish(t.Context())
	explorerFlush()
	if len(explorer.index) != 0 || explorerBudgetUsed.Load() != 0 {
		t.Fatal("revoked capture survived re-enable")
	}
}

func TestLoggingPolicyPreviewBoundary(t *testing.T) {
	h := policyFixture(t)
	t.Setenv("PAIR_BUFFER_CHAT", "1")
	policyHTTP(t, h, `{"level":"debug","retentionDays":0}`, 200)
	body := `{"model":"m","password":"secret-prefix` + strings.Repeat("z", 500) + `"}`
	postChat(h, []byte(body), map[string]string{"X-Pair-Purpose": "token=label-canary"})
	explorerFlush()
	reloadPolicyStore()
	rows, n, e := explorerSearch(explorerQuery{Text: "redacted"})
	if e != nil || n != 1 || len(rows[0].RequestPreview) > 256 || rows[0].RequestBytes != len(body) || strings.Contains(rows[0].RequestPreview, "secret-prefix") || rows[0].Purpose != "" {
		t.Fatal("unsafe preview", n, e)
	}
}

func TestLoggingPolicyRetention(t *testing.T) {
	h := policyFixture(t)
	now := time.Now().Unix()
	for id, at := range map[string]int64{"old": now - 3*86400, "new": now} {
		f, e := os.OpenFile(filepath.Join(explorerDir(), id+".pair"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			t.Fatal(e)
		}
		if e = json.NewEncoder(f).Encode(exchangeHeader{Meta: &explorerRecord{ID: id, At: at, RequestBytes: 6}}); e != nil {
			t.Fatal(e)
		}
		z := gzip.NewWriter(f)
		if _, e = z.Write([]byte("legacy")); e != nil || z.Close() != nil || f.Close() != nil {
			t.Fatal("legacy fixture write")
		}
	}
	reloadPolicyStore()
	policyHTTP(t, h, `{"level":"off","retentionDays":0}`, 200)
	reloadPolicyStore()
	var result struct{ Count int }
	if e := json.Unmarshal([]byte(checkHistoryHTTP(t, h, historyRequest("/explorer/api/export?range=all", ""), 200)), &result); e != nil || result.Count != 2 {
		t.Fatal("old records lost")
	}
	policyHTTP(t, h, `{"level":"basic","retentionDays":1}`, 200)
	reloadPolicyStore()
	if _, e := os.Stat(filepath.Join(explorerDir(), "old.pair")); !os.IsNotExist(e) {
		t.Fatal("expired file retained")
	}
	if r, e := explorerGet("new"); e != nil || r == nil || r.Request != "legacy" {
		t.Fatal("legacy record lost")
	}
}
