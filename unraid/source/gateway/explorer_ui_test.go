// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestExplorerBrowser(t *testing.T) {
	if os.Getenv("PAIR_SYNTHETIC_UI") != "1" {
		t.Skip("requires local Playwright and Chromium")
	}
	resetExplorer(t)
	loginTest(t)
	explorerLoad()
	t.Setenv("PAIR_UI_DIR", "../../webui")
	nets, _ := parseNetworks("127.0.0.0/8")
	state, gw := newTestGateway(t, sseUpstream([]string{`{"choices":[{"delta":{"content":"<img src=x onerror=alert(1)>"}}]}`}, "synthetic 1 true"))
	_, large := newTestGateway(t, sseUpstream([]string{
		`{"model":"actual-large","choices":[{"delta":{"content":"large reply"}}]}`,
		`{"usage":{"prompt_tokens":80000,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":64000}},"generation_settings":{"n_ctx":131072},"timings":{"queue_ms":1}}`,
	}, "synthetic 1 true"))
	h := dashboard(fake{}, state, goodKey, nets, gw)
	explorerSetReplay(h, goodKey)
	for i := 0; i < 26; i++ {
		if i == 0 {
			body := `{"model":"synthetic","stream":true,"messages":[{"role":"system","content":"` + strings.Repeat("word", 80000) + `"},{"role":"user","content":"needle-00"},{"role":"assistant","tool_calls":[{"id":"call-1","type":"function","function":{"name":"sample_lookup","arguments":"{}"}}]},{"role":"tool","tool_call_id":"call-1","content":"sample result"}]}`
			if w := postChat(large, []byte(body), map[string]string{"X-Pair-Trace": "test-series"}); w.Code != 200 {
				t.Fatal(w.Code)
			}
			continue
		}
		postChat(h, []byte(fmt.Sprintf(`{"model":"synthetic","messages":[{"role":"user","content":"needle-%02d"}]}`, i)), map[string]string{"X-Pair-Trace": "test-series"})
	}
	explorerFlush()
	server := httptest.NewServer(h)
	defer server.Close()
	cmd := exec.Command("node", "../../explorer-browser.cjs", server.URL)
	out, err := cmd.CombinedOutput()
	t.Log(string(out))
	if err != nil {
		t.Fatal(err)
	}
}
