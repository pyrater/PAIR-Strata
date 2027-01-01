// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Copy this file alone into an unchanged gateway tree for the control.
var abStart func(*testing.T) func(int, string, string)

func TestSyntheticAB(t *testing.T) {
	if os.Getenv("PAIR_SYNTHETIC_AB") != "1" {
		t.Skip("explicit synthetic run only")
	}
	t.Setenv("PAIR_STATE_DIR", t.TempDir())
	t.Setenv("PAIR_BUFFER_CHAT", "1")
	t.Setenv("PAIR_UNIFIED", "1")
	const workers = 5
	const rounds = 80
	const count = workers * rounds
	answer := "data: {\"choices\":[{\"delta\":{\"content\":\"synthetic\"}}]}\n\ndata: [DONE]\n\n"
	size := 4096
	if os.Getenv("PAIR_AB_LARGE") == "1" {
		size = 320000
	}
	content := strings.Repeat("abcd", size/4)
	var frames []string
	if os.Getenv("PAIR_AB_LONG") == "1" {
		rng := rand.New(rand.NewSource(42))
		varied := func(n int) string {
			const alpha = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
			b := make([]byte, n)
			for i := range b {
				b[i] = alpha[rng.Intn(len(alpha))]
			}
			return string(b)
		}
		size = 320000
		content = varied(size)
		for i := 0; i < 1024; i++ {
			frames = append(frames, `data: {"choices":[{"delta":{"content":"`+varied(128)+`"}}]}`+"\n\n")
		}
		frames = append(frames, "data: [DONE]\n\n")
		answer = strings.Join(frames, "")
		if len(answer) != 178190 {
			t.Fatal(len(answer))
		}
	}
	payload := []byte(`{"model":"bench","stream":true,"messages":[{"role":"user","content":"` + content + `"}]}`)
	_, h := newTestGateway(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		time.Sleep(50 * time.Millisecond)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Pair-Served-By", "bench-worker")
		w.Header().Set("X-Pair-Stats", "bench 0 false")
		if frames == nil {
			io.WriteString(w, answer)
			return
		}
		for i, frame := range frames {
			io.WriteString(w, frame)
			if (i+1)%16 == 0 {
				w.(http.Flusher).Flush()
			}
		}
	}))
	if abStart != nil {
		finish := abStart(t)
		defer finish(count, string(payload), answer)
	}
	durations := make([]time.Duration, count)
	var wg sync.WaitGroup
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < rounds; j++ {
				now := time.Now()
				r := httptest.NewRequest("POST", "/v1/chat/completions", bytes.NewReader(payload))
				r.RemoteAddr = "127.0.0.1:1234"
				r.Header.Set("Authorization", "Bearer "+goodKey)
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				durations[i*rounds+j] = time.Since(now)
				if w.Code != 200 || w.Body.String() != answer {
					t.Error("wire mismatch")
					return
				}
			}
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	var usage syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &usage)
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	fmt.Printf("AB size=%d rps=%.4f p95_ms=%.4f rss_KiB=%d alloc_B_req=%d\n", size, count/elapsed.Seconds(), durations[count*95/100-1].Seconds()*1000, usage.Maxrss, (after.TotalAlloc-before.TotalAlloc)/count)
}
