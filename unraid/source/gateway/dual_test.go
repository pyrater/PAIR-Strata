package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBasaltHistory(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	now := time.Now().Unix()
	r := trial{Engine: "basalt", Model: "test", At: now, Prefill: 400, Decode: 78}
	workers := map[string]basaltWorker{"n": {Remote: true, State: "ready", Model: "test", Until: now + 20, Results: []trial{r}}}
	raw, _ := json.Marshal(workers)
	saveJSON("basalt-workers", raw)
	if !readyFor(inventory{}, "test") {
		t.Fatal("unnecessary wake")
	}
	rates := map[string]profile{}
	seedProfiles(rates, workers, now)
	for id, p := range rates {
		if !strings.HasPrefix(id, "n#basalt:") || p.Decode != 78 {
			t.Fatal(id, p)
		}
	}
	if len(rates) != 1 {
		t.Fatal(rates)
	}
	w := httptest.NewRecorder()
	controlBasalt(w, change{Node: "n", Mode: "stop", Confirm: "n"})
	if w.Code != 202 {
		t.Fatal(w)
	}
	os.Remove(stateFile("basalt-workers"))
	if readyFor(inventory{}, "test") {
		t.Fatal("stale lease")
	}
}

func TestVersionLease(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	now := time.Now().Unix()
	data, _ := json.Marshal(map[string]basaltWorker{
		"a": {Until: now + 25, PairVersion: "2.6.3", State: "unsupported"},
		"b": {Until: now - 1, PairVersion: "2.6.2"},
	})
	if saveJSON("basalt-workers", data) != nil {
		t.Fatal("cannot save inventory")
	}
	if got := basaltWorkers(); len(got) != 1 || got["a"].PairVersion != "2.6.3" {
		t.Fatal(got)
	}
}

func TestRemoteUpdateRequest(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	v := basaltWorker{UpdateSession: strings.Repeat("a", 32), UpdatePhase: "idle", Until: time.Now().Unix() + 25, PairVersion: "2.6.4", LatestVersion: "2.7.0", State: "unsupported"}
	data, _ := json.Marshal(map[string]basaltWorker{"a": v})
	if saveJSON("basalt-workers", data) != nil {
		t.Fatal("write")
	}
	send := func(target, confirm string) int {
		w := httptest.NewRecorder()
		requestDesktopUpdate(w, change{Node: "a", Mode: target, Confirm: confirm})
		return w.Code
	}
	if send("2.7.0", "b") != 409 || send("2.6.4", "a") != 409 || send("https://example.org", "a") != 409 || send("2.7.0", "a") != 202 || send("2.7.0", "a") != 409 {
		t.Fatal("request validation")
	}
}

func TestRequestProbe(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	v := basaltWorker{UpdateSession: strings.Repeat("a", 32), UpdatePhase: "idle", Until: time.Now().Unix() + 25, State: "unsupported", Caps: []modelCap{{Engine: "strata", Model: "q", Slots: 1}}}
	send := func(confirm string, want int) {
		raw, _ := json.Marshal(map[string]basaltWorker{"n": v})
		if err := saveJSON("basalt-workers", raw); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		requestProbe(w, change{Node: "n", Confirm: confirm, Engine: "strata", Model: "q", Mode: "Vision"})
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	send("n", 409)
	v.Probe = "idle"
	send("n", 409)
	v.Caps[0].Testable = true
	v.Caps[0].Vision = -1
	send("n", 409)
	v.Caps[0].Vision = 0
	send("", 409)
	send("n", 202)
	send("n", 409)
}

func TestSavedEvidenceDoesNotGrantRouting(t *testing.T) {
	d := classify("m", "", "strata", []byte(`{"messages":[{"content":[{"type":"image_url"}]}],"tools":[{}]}`))
	c := modelCap{Saved: 63, Passed: 63, Vision: -1, Tools: 1}
	if d.fits(c) {
		t.Fatal("cache overrode vision off")
	}
	c.Vision = 1
	if !d.fits(c) {
		t.Fatal("confirmed capabilities rejected")
	}
	c.Tools = -1
	if d.fits(c) {
		t.Fatal("cache overrode tools off")
	}
}

func TestCapabilitySeries(t *testing.T) {
	c := modelCap{Testable: true}
	if c.canTest("Series") {
		t.Fatal("legacy worker")
	}
	c.Series = true
	if !c.canTest("Series") {
		t.Fatal("series missing")
	}
	c.Unsupported = 63
	if c.canTest("Series") {
		t.Fatal("nothing eligible")
	}
}

func TestRuntimeContextOnly(t *testing.T) {
	c := modelCap{Context: 131072, NativeContext: 262144, Slots: 2}
	if !(demands{tokens: 131072}).fits(c) || (demands{tokens: 131073}).fits(c) {
		t.Fatal("native maximum or slot count influenced runtime context")
	}
}

func TestEditBasaltPreset(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	rev := strings.Repeat("a", 64)
	v := basaltWorker{UpdateSession: strings.Repeat("b", 32), UpdatePhase: "idle", State: "ready", Until: time.Now().Unix() + 25, Preset: &presetOptions{Revision: rev}}
	q := change{Node: "pc", Confirm: "pc", Mode: "ready", Preset: &presetOptions{Revision: rev, Vision: "dynamic"}}
	send := func(want int) {
		raw, _ := json.Marshal(map[string]basaltWorker{"pc": v})
		if err := saveJSON("basalt-workers", raw); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		editBasalt(w, q)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	send(409)
	v.Remote = true
	q.Preset.Vision = "--vision-exe"
	send(409)
	q.Preset.Vision = "cpu"
	q.Preset.Context = 1
	send(409)
	q.Preset.Context = 131072
	q.Preset.Running = 65
	send(409)
	q.Preset.Running = 2
	v.Probe = "testing"
	send(409)
	v.Probe = "idle"
	q.Confirm = ""
	send(409)
	q.Confirm = "pc"
	send(202)
	send(409)
}
