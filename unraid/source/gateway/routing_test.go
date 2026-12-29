package main

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRouting(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	key := strings.Repeat("a", 40)
	if err := os.WriteFile(adminPath(), []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	nets, _ := parseNetworks("127.0.0.0/8")
	check := func(body, token string, status int, want string) {
		r := httptest.NewRequest("POST", "http://localhost:17840/manage", strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:1234"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:17840")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		manage(w, r, &testPeer{}, nets, "inference")
		if w.Code != status || !strings.Contains(w.Body.String(), want) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	get := `{"action":"routing"}`
	save := `{"action":"save-routing","mode":"fixed","order":["b","a"]}`
	check(get, key, 200, "smart")
	check(get, key, 200, `"cacheAware":true`)
	check(`{"action":"save-routing","mode":"smart","cacheAware":false,"order":[]}`, key, 200, `"cacheAware":false`)
	check(save, "wrong", 401, "")
	check(save, key, 200, "fixed")
	check(get, key, 200, `"cacheAware":false`)
	check(strings.Replace(save, "\"b\"", "\"a\"", 1), key, 400, "")
	check(get, key, 200, `["b","a"]`)
}
