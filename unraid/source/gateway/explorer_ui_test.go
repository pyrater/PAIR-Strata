// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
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
	h := dashboard(fake{}, state, goodKey, nets, gw)
	explorerSetReplay(h, goodKey)
	for i := 0; i < 26; i++ {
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
