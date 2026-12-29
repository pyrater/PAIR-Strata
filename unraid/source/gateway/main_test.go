package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newTestGateway(t *testing.T, upstream http.Handler) (*coreState, http.Handler) {
	t.Helper()
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	_, p, _ := net.SplitHostPort(strings.TrimPrefix(server.URL, "http://"))
	port, _ := strconv.ParseInt(p, 10, 64)
	state := &coreState{}
	state.port.Store(port)
	nets, err := parseNetworks("127.0.0.0/8,192.168.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	return state, gateway(state, "test-token-with-32-characters-minimum", nets)
}
func call(h http.Handler, method, path, token, ip string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.RemoteAddr = ip
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const goodKey = "test-token-with-32-characters-minimum"

func TestGatewayAuthAndAllowlist(t *testing.T) {
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("X-Api-Key") != "" {
			t.Error("gateway credential leaked")
		}
		w.Write([]byte("ok"))
	}))
	for _, tc := range []struct {
		method, path, key, ip string
		code                  int
	}{
		{"GET", "/v1/models", "", "127.0.0.1:123", 401},
		{"GET", "/v1/models", "bad", "127.0.0.1:123", 401},
		{"GET", "/v1/models", goodKey, "8.8.8.8:123", 403},
		{"GET", "/v1/models", goodKey, "192.168.1.5:123", 200},
		{"POST", "/v1/models", goodKey, "127.0.0.1:123", 405},
		{"POST", "/admin", goodKey, "127.0.0.1:123", 404},
		{"GET", "/healthz", "", "127.0.0.1:123", 200},
	} {
		if got := call(h, tc.method, tc.path, tc.key, tc.ip).Code; got != tc.code {
			t.Errorf("%s %s got %d want %d", tc.method, tc.path, got, tc.code)
		}
	}
}
func TestGatewayForwardsBodyAndStripsHeaders(t *testing.T) {
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if string(b) != "{\"model\":\"test\",\"stream\":true}" || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("body/path changed: %s %s", b, r.URL.Path)
		}
		for _, key := range []string{"Authorization", "X-Api-Key", "Cookie", "Origin", "X-Forwarded-For"} {
			if r.Header.Get(key) != "" {
				t.Errorf("forwarded %s", key)
			}
		}
		w.WriteHeader(202)
		w.Write([]byte("accepted"))
	}))
	r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader("{\"model\":\"test\",\"stream\":true}"))
	r.RemoteAddr = "127.0.0.1:22"
	r.Header.Set("X-Api-Key", goodKey)
	r.Header.Set("Cookie", "private=value")
	r.Header.Set("Origin", "http://other")
	r.Header.Set("X-Forwarded-For", "8.8.8.8")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 202 || w.Body.String() != "accepted" {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestGatewayStreaming(t *testing.T) {
	unblock := make(chan struct{})
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-unblock:
		case <-time.After(3 * time.Second):
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	req, _ := http.NewRequest("POST", srv.URL+"/v1/chat/completions", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+goodKey)
	c := &http.Client{Timeout: 2 * time.Second}
	response, err := c.Do(req)
	if err != nil {
		close(unblock)
		t.Fatal(err)
	}
	defer response.Body.Close()
	line, err := bufio.NewReader(response.Body).ReadString('\n')
	close(unblock)
	if line != "data: first\n" || err != nil {
		t.Fatal(line, err)
	}
}
func TestNotReady(t *testing.T) {
	s, h := newTestGateway(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("should not forward") }))
	s.port.Store(0)
	if got := call(h, "POST", "/v1/responses", goodKey, "127.0.0.1:22").Code; got != 503 {
		t.Fatal(got)
	}
	if got := call(h, "GET", "/healthz", "", "127.0.0.1:22").Code; got != 503 {
		t.Fatal(got)
	}
}
func TestPersistentAPIKey(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	a, err := loadKey()
	if err != nil {
		t.Fatal(err)
	}
	b, err := loadKey()
	if err != nil || a != b || len(a) < 32 {
		t.Fatal("key not persistent", err)
	}
}

// Opt-in: launches the actual merged PAIR broker and workers, with fresh state.
// Never run beside another PAIR installation: the integration owns default PAIR ports.
func TestRealPAIRBrokerIntegration(t *testing.T) {
	bin := os.Getenv("PAIR_CORE_INTEGRATION_BIN")
	if bin == "" {
		t.Skip("set PAIR_CORE_INTEGRATION_BIN to opt in")
	}
	t.Setenv("PAIR_BIN_DIR", bin)
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	b, err := startBroker()
	if err != nil {
		t.Fatal(err)
	}
	defer b.stop()
	state := &coreState{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go state.poll(ctx, b)
	deadline := time.Now().Add(20 * time.Second)
	for state.port.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	wService := httptest.NewRecorder()
	service(wService, b, change{Action: "log-level", Level: "warn"}, ctx)
	if wService.Code != 200 || savedLevel() != "warn" {
		t.Fatal(wService.Body.String())
	}
	if state.port.Load() == 0 {
		t.Fatal("Strata facade not ready")
	}
	t.Logf("real facade bound port %d", state.port.Load())
	nets, _ := parseNetworks("127.0.0.0/8")
	h := gateway(state, goodKey, nets)
	if w := call(h, "GET", "/healthz", "", "127.0.0.1:1"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(h, "GET", "/v1/models", "", "127.0.0.1:1"); w.Code != 401 {
		t.Fatal(w.Code)
	}
	w := call(h, "GET", "/v1/models", goodKey, "127.0.0.1:1")
	t.Logf("real PAIR model list without workers: status=%d payload=%s", w.Code, w.Body.String())
	if w.Code == 401 || w.Code == 403 || w.Code == 404 || w.Code == 502 {
		t.Fatalf("unexpected PAIR response: %d %s", w.Code, w.Body.String())
	}
	admin := adminHandler(b, state, "127.0.0.1:17840")
	for _, cmd := range []string{"status", "nodes", "members", "targets", "pending"} {
		req := httptest.NewRequest("POST", "/command", strings.NewReader(fmt.Sprintf("{\"command\":%q}", cmd)))
		rec := httptest.NewRecorder()
		admin.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", cmd, rec.Code, rec.Body.String())
		}
	}
}
