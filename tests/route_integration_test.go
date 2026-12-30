package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStrictRoadmapLocal(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Pair-Target") != "" || r.Header.Get("X-Pair-Job") != "" {
			t.Error("internal header")
		}
		hits.Add(1)
		w.Header().Set("X-Pair-Served-By", "spoof")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"okay"}}]}`)
	}))
	defer up.Close()
	d := NewDiscovery()
	d.AddManual(nodeForModel(t, "worker", up.URL, "qwen"))
	profile, _ := profileFor("strata")
	p := testProxy(profile, d, profile.FacadePort)
	for _, target := range []string{"strata:", "auto:", "basalt:", "strata:other"} {
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"qwen"}`))
		r.RemoteAddr = "127.0.0.1:44555"
		r.Header.Set("X-Pair-Target", target)
		r.Header.Set("X-Pair-Job", strings.Repeat("a", 32))
		r.Header.Set("X-Pair-Trace", "1")
		w := httptest.NewRecorder()
		p.soleFacade().handlePlain(w, r)
		if target == "auto:" || target == "strata:" {
			if w.Code != 200 || w.Header().Get("X-Pair-Served-By") != "worker" || w.Header().Get("X-Pair-Engine") != "strata" {
				t.Errorf("%s %d %v %s", target, w.Code, w.Header(), w.Body)
			}
		} else if w.Code < 400 {
			t.Error("target restriction", target, w.Code)
		}
	}
	if hits.Load() != 2 {
		t.Error(hits.Load())
	}
}
func TestFreshModelTieLocal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PAIR_STATE_DIR", dir)
	os.WriteFile(filepath.Join(dir, "routing.json"), []byte(`{"mode":"smart","order":["a","b"]}`), 0600)
	for _, age := range []int64{0, 80} {
		os.WriteFile(filepath.Join(dir, "forecast.json"), []byte(fmt.Sprintf(`{"At":%d,"Loaded":{"b":["qwen"]}}`, time.Now().Unix()-age)), 0600)
		p := prProxy(t)
		p.SetPriority([]string{"a", "b"})
		list, _ := p.reserveCandidate(p.soleFacade(), []candidate{{id: "a"}, {id: "b"}}, predict("qwen", []byte("{}")))
		if (list[0].id == "b") != (age == 0) {
			t.Errorf("age %d selected %s", age, list[0].id)
		}
	}
}

func TestPreviewNativeBasalt(t *testing.T) {
	if os.Getenv("PAIR_UNIFIED") != "1" {
		t.Skip("requires unified startup")
	}
	profile, ok := profileFor("basalt")
	if !ok || profile.FacadePort != 18081 || profile.EnginePortBase != 18080 {
		t.Fatal("missing dedicated profile")
	}
	d := NewDiscovery()
	d.AddManual(nodeForModel(t, "wrong", "http://127.0.0.1:11112", "qwen"))
	p := testProxy(profile, d, profile.FacadePort)
	if len(p.soleFacade().resolveCandidates("qwen")) != 0 {
		t.Fatal("unverified node leaked into Basalt")
	}
}
