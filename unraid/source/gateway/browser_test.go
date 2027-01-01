package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWebUISessions(t *testing.T) {
	admin := loginTest(t)
	nets, _ := parseNetworks("127.0.0.0/8")
	call := func(path, body string, c *http.Cookie, header bool, origin string, code int) *httptest.ResponseRecorder {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "localhost:17840"
		r.RemoteAddr = "127.0.0.1:40000"
		r.Header.Set("Content-Type", "application/json")
		if header {
			r.Header.Set("X-Pair-WebUI", "1")
		}
		r.Header.Set("Origin", origin)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		dashboard(fake{}, &coreState{}, "api", nets, http.NotFoundHandler()).ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s got %d want %d", path, w.Code, code)
		}
		return w
	}
	const origin = "http://localhost:17840"
	const login = "/pair-ui/login"
	const view = "/pair-ui/overview"
	body := "{\"password\":\"" + admin + "\",\"remember\":true}"
	call(login, body, nil, true, "http://example.org", 403)
	call(login, body, nil, false, origin, 403)
	call(login, "{\"password\":\"api\"}", nil, true, origin, 401)
	c := call(login, body, nil, true, origin, 200).Result().Cookies()[0]
	if c.MaxAge != 2592000 || !c.HttpOnly || c.Path != "/pair-ui/" || c.SameSite != http.SameSiteStrictMode {
		t.Fatal("bad cookie")
	}
	call(view, "", c, true, origin, 200)
	call("/overview", "", c, true, origin, 401)
	call("/pair-ui/manage", "{\"action\":\"unlock\"}", c, true, origin, 200)
	call("/pair-ui/manage", "{\"action\":\"unlock\"}", c, true, "http://other", 403)
	call(view, "", c, false, origin, 403)
	call("/pair-ui/v1/embeddings", "{}", c, true, origin, 404)
	call("/pair-ui/password", "{\"newPassword\":\"x\"}", c, true, origin, 401)
	pwd := " space ♥ "
	b, _ := json.Marshal(map[string]string{"password": admin, "newPassword": pwd})
	d := call("/pair-ui/password", string(b), c, true, origin, 200).Result().Cookies()[0]
	if d.MaxAge != 0 || d.Value == c.Value {
		t.Fatal("session rotation")
	}
	call(view, "", c, true, origin, 401)
	call(view, "", d, true, origin, 200)
	call(login, "{\"password\":\"space ♥\"}", nil, true, origin, 401)
	raw, _ := os.ReadFile(stateFile("browser-login"))
	for _, secret := range []string{admin, pwd, c.Value, d.Value} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("plaintext credential saved")
		}
	}
	b, _ = json.Marshal(map[string]string{"password": pwd})
	e := call(login, string(b), nil, true, origin, 200).Result().Cookies()[0]
	call("/pair-ui/logout", "{}", e, true, origin, 200)
	call(view, "", e, true, origin, 401)
	call(view, "", d, true, origin, 200)
	data, _ := loadBrowser()
	for k := range data.Sessions {
		data.Sessions[k] = time.Now().Unix() - 1
	}
	if data.save() != nil {
		t.Fatal("state")
	}
	call(view, "", d, true, origin, 401)
	c = call(login, body, nil, true, origin, 200).Result().Cookies()[0]
	os.WriteFile(adminPath(), []byte(strings.Repeat("z", 44)), 0600)
	call(view, "", c, true, origin, 401)
}
func TestPreviousCapsAndRequester(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	n := row{"identityVerification": json.RawMessage("\"pinned\""), "hostUuid": json.RawMessage("\"worker\"")}
	data := map[string]any{"nodes": []row{n}}
	workers := map[string]basaltWorker{"worker": {Caps: []modelCap{{Engine: "basalt", Model: "m", Tools: 1, Saved: 2, Passed: 2}}}}
	if len(previousCaps(data, workers)) != 0 {
		t.Fatal("duplicated live capabilities")
	}
	if old := previousCaps(data, nil)["worker"]; len(old) != 1 || old[0].Passed != 2 {
		t.Fatal("lost tools on pause")
	}
	n["identityVerification"] = json.RawMessage("\"unverified\"")
	if len(previousCaps(data, nil)) != 0 {
		t.Fatal("unverified worker")
	}
	clients.Lock()
	clients.names["192.0.2.100"] = clientName{"desk", time.Now().Add(time.Minute)}
	clients.Unlock()
	noteRequester("gw-sample", "[::ffff:192.0.2.100]:789")
	finishRequester("gw-sample")
	j := row{"id": json.RawMessage("\"gw-sample\"")}
	annotateRequesters([]row{j})
	if string(j["requestIP"]) != "\"192.0.2.100\"" || string(j["requestHost"]) != "\"desk\"" {
		t.Fatal("missing client")
	}
}
