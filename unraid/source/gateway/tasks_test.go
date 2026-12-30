package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTaskJobs(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	ctx, done := trackJob(context.Background())
	defer done()
	id := ctx.Value(jobContext{}).(string)
	data, _ := json.Marshal(waiting{ID: id, Model: "m", Need: "vision", Since: time.Now().UnixMilli(), Position: 1, Wake: []string{"hidden"}})
	if saveJSON("waiting-"+id, data) != nil {
		t.Fatal("save")
	}
	rows := queueRows(nil)
	raw, _ := json.Marshal(rows)
	if len(rows) != 1 || !strings.Contains(string(raw), "vision") || strings.Contains(string(raw), "hidden") {
		t.Fatal(string(raw))
	}
	if !stopJob(id) || ctx.Err() == nil || len(queueRows(nil)) != 0 {
		t.Fatal("cancel")
	}
}
func TestTaskPolicy(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	q := defaultTasks()
	q.Limit = 0
	save := func(cfg *queuePolicy) int {
		w := httptest.NewRecorder()
		manageRouting(w, change{Action: "save-routing", Mode: "smart", Tasks: cfg})
		return w.Code
	}
	if save(&q) != 400 {
		t.Fatal("invalid limit")
	}
	q.Limit = 7
	q.Seconds = 33
	q.Preserve = false
	if save(&q) != 200 || save(nil) != 200 {
		t.Fatal("save")
	}
	w := httptest.NewRecorder()
	manageRouting(w, change{Action: "routing"})
	var cfg routeSettings
	if json.Unmarshal(w.Body.Bytes(), &cfg) != nil || cfg.Tasks != q {
		t.Fatal(w.Body.String())
	}
}
