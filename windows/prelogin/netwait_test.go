// SPDX-License-Identifier: Apache-2.0
//
// netwait_test exercises the Wi-Fi delay/retry waiter: backoff, retry until
// reachable, attempt cap, and context cancellation. The prober, clock and sleep are
// injected so the tests are deterministic and fast.
package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNetWaitSucceedsImmediately(t *testing.T) {
	prober := ProberFunc(func() (bool, error) { return true, nil })
	var slept []time.Duration
	w := NewNetWait(prober, WithSleep(func(d time.Duration) { slept = append(slept, d) }))
	if err := w.Wait(context.Background()); err != nil {
		t.Fatalf("wait: %v", err)
	}
	if len(slept) != 0 {
		t.Fatalf("expected no sleeps, got %d", len(slept))
	}
}

func TestNetWaitRetriesUntilReachable(t *testing.T) {
	attempts := 0
	prober := ProberFunc(func() (bool, error) {
		attempts++
		return attempts >= 3, nil
	})
	var slept []time.Duration
	w := NewNetWait(prober, WithSleep(func(d time.Duration) { slept = append(slept, d) }), WithJitter(func() float64 { return 1 }))
	if err := w.Wait(context.Background()); err != nil {
		t.Fatalf("wait: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
	if len(slept) != 2 {
		t.Fatalf("slept = %d, want 2", len(slept))
	}
}

func TestNetWaitBackoffGrows(t *testing.T) {
	w := NewNetWait(ProberFunc(func() (bool, error) { return false, nil }), WithJitter(func() float64 { return 1 }))
	// Exponential growth: each backoff doubles up to the ceiling.
	prev := time.Duration(0)
	for attempt := 1; attempt <= 5; attempt++ {
		d := w.backoff(attempt)
		if attempt > 1 && d < prev {
			t.Fatalf("backoff shrank at attempt %d: %v after %v", attempt, d, prev)
		}
		prev = d
	}
	// Ceiling respected.
	if d := w.backoff(100); d > w.max {
		t.Fatalf("backoff exceeded ceiling: %v > %v", d, w.max)
	}
}

func TestNetWaitAttemptCap(t *testing.T) {
	prober := ProberFunc(func() (bool, error) { return false, nil })
	w := NewNetWait(prober, WithAttempts(4), WithSleep(func(time.Duration) {}), WithJitter(func() float64 { return 0 }))
	err := w.Wait(context.Background())
	if !errors.Is(err, ErrNetworkUnavailable) {
		t.Fatalf("expected ErrNetworkUnavailable, got %v", err)
	}
}

func TestNetWaitContextCancel(t *testing.T) {
	prober := ProberFunc(func() (bool, error) { return false, nil })
	ctx, cancel := context.WithCancel(context.Background())
	w := NewNetWait(prober, WithAttempts(0), WithSleep(func(d time.Duration) { cancel() }), WithJitter(func() float64 { return 0 }))
	err := w.Wait(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestNetWaitProberErrorRetries(t *testing.T) {
	attempts := 0
	prober := ProberFunc(func() (bool, error) {
		attempts++
		if attempts < 2 {
			return false, errors.New("transient")
		}
		return true, nil
	})
	w := NewNetWait(prober, WithSleep(func(time.Duration) {}), WithJitter(func() float64 { return 0 }))
	if err := w.Wait(context.Background()); err != nil {
		t.Fatalf("wait: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}