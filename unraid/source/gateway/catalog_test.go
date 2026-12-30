// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnifiedEndpoints(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	t.Setenv("PAIR_UNIFIED", "1")
	if err := saveJSON("catalog", []byte(`{"fast":{"engine":"basalt","model":"actual","worker":"node-1"},"coding":{"engine":"lmstudio","model":"coder"}}`)); err != nil {
		t.Fatal(err)
	}
	state, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			fmt.Fprint(w, `{"object":"list","data":[{"id":"actual"}]}`)
			return
		}
		var q struct {
			Model  string
			Stream bool
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || !q.Stream || r.Header.Get("Authorization") != "" {
			t.Error("payload or auth")
		}
		switch q.Model {
		case "actual":
			if r.Header.Get("X-Pair-Target") != "basalt:node-1" {
				t.Error("lost node restriction")
			}
		case "coder":
			if r.Header.Get("X-Pair-Target") != "lmstudio:" {
				t.Error("wrong facade")
			}
		case "literal":
			if r.Header.Get("X-Pair-Target") != "" {
				t.Error("target injection")
			}
		default:
			t.Error(q.Model)
		}
		fmt.Fprint(w, `{"choices":[]}`)
	}))
	state.broker = testInventory(fmt.Sprintf(`{"ready":true,"port":%d}`, state.port.Load()))
	list := call(h, "GET", "/v1/models", goodKey, "127.0.0.1:1000")
	if list.Code != 200 || !strings.Contains(list.Body.String(), "pair/coding") || !strings.Contains(list.Body.String(), "actual") {
		t.Fatal(list.Body)
	}
	for _, model := range []string{"pair/fast", "pair/coding", "literal", "pair/unknown"} {
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(fmt.Sprintf(`{"model":%q,"stream":true}`, model)))
		r.RemoteAddr = "127.0.0.1:1000"
		r.Header.Set("X-Pair-Target", "bad")
		r.Header.Set("Authorization", "Bearer "+goodKey)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if model == "pair/unknown" && w.Code != 404 || model != "pair/unknown" && w.Code != 200 {
			t.Fatal(model, w.Code, w.Body)
		}
	}
	for _, raw := range []string{`{"bad":{"engine":"custom","localPort":17840,"model":"x"}}`, `{"bad":{"engine":"url","model":"x"}}`} {
		if err := saveJSON("catalog", []byte(raw)); err != nil {
			t.Fatal(err)
		}
		if _, err := aliases(); err == nil {
			t.Fatal("unsafe alias")
		}
	}
	t.Setenv("PAIR_UNIFIED", "0")
	if a, err := aliases(); err != nil || len(a) != 0 {
		t.Fatal("opt-in required")
	}
}

func TestCustomWithoutStrata(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	t.Setenv("PAIR_UNIFIED", "1")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("X-Pair-Job") != "" {
			t.Error("credential or internal header leaked")
		}
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"known"}]}`)
			return
		}
		http.Redirect(w, r, "http://example.invalid", 307)
	}))
	defer server.Close()
	port := strings.TrimPrefix(server.URL, "http://127.0.0.1:")
	state, h := newTestGateway(t, http.NotFoundHandler())
	state.port.Store(0)
	for _, m := range []string{"known", "missing"} {
		if err := saveJSON("catalog", []byte(fmt.Sprintf(`{"fast":{"engine":"custom","localPort":%s,"model":%q}}`, port, m))); err != nil {
			t.Fatal(err)
		}
		list := call(h, "GET", "/v1/models", goodKey, "127.0.0.1:1000")
		if list.Code != 200 || !strings.Contains(list.Body.String(), "pair/fast") {
			t.Fatal(list.Code, list.Body)
		}
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"pair/fast"}`))
		r.RemoteAddr = "127.0.0.1:1000"
		r.Header.Set("Authorization", "Bearer "+goodKey)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code < 500 || w.Header().Get("Location") != "" || m == "missing" && w.Code != 503 {
			t.Fatal(w.Code, w.Body)
		}
	}
}
