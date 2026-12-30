package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type fake struct{}

func (fake) rpc(_ context.Context, m string, _ any) (json.RawMessage, error) {
	return json.RawMessage(`{"nodes":[{"name":"Joe","pin":"secret","info":{"peer":"secret","GPUs":[]}}],"workloads":[{"model":"q","error":"secret","requesterId":"secret"}]}`), nil
}
func loginTest(t *testing.T) string {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	k := strings.Repeat("a", 42)
	if err := os.WriteFile(adminPath(), []byte(k), 0600); err != nil {
		t.Fatal(err)
	}
	return k
}
func TestWeb(t *testing.T) {
	admin := loginTest(t)
	ui := "../webui"
	if _, err := os.Stat(ui + "/index.html"); os.IsNotExist(err) {
		ui = "../../webui"
	}
	t.Setenv("PAIR_UI_DIR", ui)
	nets, _ := parseNetworks("127.0.0.1/32")
	h := dashboard(fake{}, &coreState{}, "key", nets, http.NotFoundHandler())
	for _, tc := range []struct {
		path, key, ip string
		code          int
	}{{"/", "", "127.0.0.1", 200}, {"/overview", "", "127.0.0.1", 401}, {"/overview", "key", "127.0.0.1", 401}, {"/overview", admin, "127.0.0.1", 200}, {"/overview", "key", "192.168.1.5", 403}, {"/command", "key", "127.0.0.1", 404}} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.RemoteAddr = tc.ip + ":1234"
		r.Header.Set("Authorization", "Bearer "+tc.key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code || strings.Contains(w.Body.String(), "secret") {
			t.Fatal(tc.path, w.Code)
		}
	}
}
func TestActual(t *testing.T) {
	if os.Getenv("TEST_PAIR") != "yes" {
		t.Skip()
	}
	b, err := startBroker()
	if err != nil {
		t.Fatal(err)
	}
	defer b.stop()
	nets, _ := parseNetworks("127.0.0.1/32")
	s := &coreState{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.poll(ctx, b)
	srv := httptest.NewServer(dashboard(b, s, "testing", nets, gateway(s, "testing", nets)))
	defer srv.Close()
	time.Sleep(3 * time.Second)
	req, _ := http.NewRequest("GET", srv.URL+"/overview", nil)
	req.Header.Set("Authorization", "Bearer "+loginTest(t))
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var doc map[string]json.RawMessage
	if json.NewDecoder(res.Body).Decode(&doc) != nil || res.StatusCode != 200 {
		t.Fatal("overview failed")
	}
	for _, k := range []string{"nodes", "members", "jobs", "targets"} {
		if doc[k] == nil {
			t.Error("missing", k)
		}
	}
}
func TestLiveUI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PAIR_UI_DIR", dir)
	nets, _ := parseNetworks("127.0.0.1/32")
	h := dashboard(fake{}, &coreState{}, "key", nets, http.NotFoundHandler())
	for path, file := range map[string]string{"/": "index.html", "/app.js": "app.js", "/style.css": "style.css"} {
		read := func() *httptest.ResponseRecorder {
			r := httptest.NewRequest("GET", path, nil)
			r.RemoteAddr = "127.0.0.1:123"
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w
		}
		name := dir + "/" + file
		for _, body := range []string{"before", "after"} {
			if err := os.WriteFile(name, []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
			if w := read(); w.Code != 200 || w.Body.String() != body || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(path)
			}
		}
		os.Remove(name)
		if err := os.Symlink("/etc/passwd", name); err != nil {
			t.Fatal(err)
		}
		if read().Code != 503 {
			t.Fatal("symlink permitted")
		}
	}
}

func TestOneLogin(t *testing.T) {
	admin := loginTest(t)
	nets, _ := parseNetworks("127.0.0.1/32")
	h := gateway(&coreState{}, "api", nets)
	for _, path := range []string{"/v1/models", "/v1/chat/completions"} {
		for _, key := range []string{"api", admin, "invalid"} {
			w := call(h, paths[path], path, key, "127.0.0.1:1")
			want := 503
			if key == "invalid" {
				want = 401
			}
			if w.Code != want {
				t.Fatal(path, w.Code)
			}
		}
	}
}

func TestJobHistoryPerState(t *testing.T) {
	rows := []row{{"state": json.RawMessage(`"running"`)}, {"state": json.RawMessage(`"failed"`)}}
	for i := 0; i < 125; i++ {
		rows = append(rows, row{"state": json.RawMessage(`"completed"`)})
	}
	result := recentJobs(rows)
	if len(result) != 102 || string(result[0]["state"]) != `"running"` || string(result[1]["state"]) != `"failed"` {
		t.Fatal("lost active or rare states")
	}
}
