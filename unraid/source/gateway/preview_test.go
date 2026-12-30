package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestPreviewBufferedChat(t *testing.T) {
	t.Setenv("PAIR_BUFFER_CHAT", "1")
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Stream bool }
		if json.NewDecoder(r.Body).Decode(&req) != nil || !req.Stream {
			t.Error("expected internal stream")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Pair-Served-By", "one")
		fmt.Fprint(w, `data: {"id":"chat1","choices":[{"delta":{"role":"assistant","reasoning_content":"why"}}]}

data: {"id":"chat1","choices":[{"delta":{"content":"Hel"}}]}

data: {"choices":[{"delta":{"content":"lo"},"finish_reason":"stop"}]}

data: {"choices":[],"usage":{"completion_tokens":2}}

data: [DONE]

`)
	}))
	r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"q","messages":[{"role":"user","content":"Hi"}],"stream":false}`))
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("Authorization", "Bearer "+goodKey)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Body.String(), `"content":"Hello"`) || !strings.Contains(w.Body.String(), "why") || !strings.Contains(w.Body.String(), `"completion_tokens":2`) {
		t.Fatal(w.Code, w.Body)
	}
	if _, err := collectChat(strings.NewReader("data: [DONE]\n")); err == nil {
		t.Error("incomplete stream accepted")
	}
	for _, s := range []string{`{"audio":{},"stream":false,"messages":[{"content":"hello"}]}`, `{"stream":true,"messages":[{"content":"hi"}]}`} {
		var fields map[string]json.RawMessage
		json.Unmarshal([]byte(s), &fields)
		if requestProgress(r, fields) {
			t.Error("modified advanced request")
		}
	}
}
func TestPreviewCatalog(t *testing.T) {
	t.Setenv("PAIR_UNIFIED", "1")
	admin := loginTest(t)
	post := func(key string, q change) (int, string) {
		raw, _ := json.Marshal(q)
		r := httptest.NewRequest("POST", "http://127.0.0.1:17840/manage", strings.NewReader(string(raw)))
		r.RemoteAddr = "127.0.0.1:1"
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Origin", "http://127.0.0.1:17840")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		manage(w, r, fake{}, []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, goodKey)
		var v struct{ Revision string }
		json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v.Revision
	}
	_, rev := post(admin, change{Action: "catalog"})
	q := change{Action: "save-catalog", Confirm: rev, Catalog: catalog{"fast": {Engine: "custom", Model: "m", LocalPort: 18090}}}
	if c, _ := post(goodKey, q); c != 401 {
		t.Fatal(c)
	}
	if c, _ := post(admin, q); c != 400 {
		t.Fatal(c)
	}
	t.Setenv("PAIR_CUSTOM_PORTS", "18090")
	if c, _ := post(admin, q); c != 200 {
		t.Fatal(c)
	}
	if c, _ := post(admin, q); c != 409 {
		t.Fatal(c)
	}
	b := testInventory(`{"nodes":[{"identityVerification":"pinned","hostUuid":"w","loadedByEngine":{"ollama":["m"]}},{"identityVerification":"unverified","modelsByEngine":{"strata":["ignored"]}}]}`)
	if chooseEngine(t.Context(), b, destination{Engine: "auto", Model: "m"}) != "ollama" || fmt.Sprint(discoveredModels(t.Context(), b)) != "[pair/ollama/m]" {
		t.Fatal("wrong model inventory")
	}
}
