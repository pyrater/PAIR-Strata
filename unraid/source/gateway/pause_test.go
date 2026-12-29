package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkerPauses(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PAIR_STATE_DIR", dir)
	if len(workerPauses()) != 0 {
		t.Fatal("missing state")
	}
	if err := os.WriteFile(filepath.Join(dir, "worker-pauses.json"), []byte(`{"a":{"state":"paused","reason":"pc","expires":4000000000},"b":{"state":"paused","expires":5}}`), 0600); err != nil {
		t.Fatal(err)
	}
	got := workerPauses()
	if len(got) != 1 || got["a"].Reason != "pc" {
		t.Fatal(got)
	}
}
