package main

import (
	"testing"
	"time"
)

func TestClearPerformanceSeries(t *testing.T) {
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	old := perf.archive
	defer func() { perf.archive = old }()
	perf.archive = archive{map[int64]map[string]*totals{}, map[string]profile{}}
	now := time.Now().Unix()
	bucket("joe", now).Paused = 39
	bucket("joe#basalt", now).Requests = 2
	day := archiveDay(now/86400 - 7)
	if err := saveJSON(day, []byte(`{"1":{"joe":{"Paused":1}}}`)); err != nil {
		t.Fatal(err)
	}
	if err := persistPerformance(true); err != nil {
		t.Fatal(err)
	}
	if err := clearHistory("joe"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if len(perf.Buckets) != 1 || len(perf.Buckets[now-now%300]) != 1 || bucket("joe#basalt", now).Requests != 2 {
			t.Fatal(perf.Buckets)
		}
		loadPerformance()
	}
}
