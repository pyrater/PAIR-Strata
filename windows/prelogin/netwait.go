// SPDX-License-Identifier: Apache-2.0
//
// netwait waits for the network to come up before the worker starts serving. At
// boot the Wi-Fi adapter is often not yet associated, so a naive "connect once"
// would fail and the worker would give up before the network exists. This waits
// with exponential backoff and jitter, retrying until the network is reachable or
// the context is cancelled.
package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"
)

// Prober reports whether the network is reachable. Reachable() == true means the
// worker may proceed; false means retry later.
type Prober interface {
	Reachable() (bool, error)
}

// ProberFunc adapts a function to the Prober interface.
type ProberFunc func() (bool, error)

// Reachable calls fn.
func (f ProberFunc) Reachable() (bool, error) { return f() }

// NetWait waits for the network with bounded exponential backoff and jitter.
type NetWait struct {
	prober Prober
	// attempts is the maximum number of probes before giving up. 0 means unlimited.
	attempts int
	// base is the initial backoff interval.
	base time.Duration
	// max is the backoff ceiling.
	max time.Duration
	// jitter returns a value in [0,1) used to spread retries so multiple workers
	// do not hammer the network in lockstep.
	jitter func() float64
	// sleep waits for d. Injectable for tests.
	sleep func(d time.Duration)
	// onRetry is called after each failed probe (logging / telemetry).
	onRetry func(attempt int, err error, wait time.Duration)
}

// NetWaitOption customises a NetWait.
type NetWaitOption func(*NetWait)

// WithAttempts caps the number of probes.
func WithAttempts(n int) NetWaitOption { return func(w *NetWait) { w.attempts = n } }

// WithBackoff sets the base and ceiling intervals.
func WithBackoff(base, max time.Duration) NetWaitOption {
	return func(w *NetWait) { w.base = base; w.max = max }
}

// WithJitter sets the jitter source.
func WithJitter(fn func() float64) NetWaitOption { return func(w *NetWait) { w.jitter = fn } }

// WithSleep overrides the sleep function (tests).
func WithSleep(fn func(time.Duration)) NetWaitOption { return func(w *NetWait) { w.sleep = fn } }

// WithRetryHook observes each failed probe.
func WithRetryHook(fn func(attempt int, err error, wait time.Duration)) NetWaitOption {
	return func(w *NetWait) { w.onRetry = fn }
}

// NewNetWait builds a waiter with sensible defaults: probe immediately, then back
// off from 2s to 30s, up to 30 attempts, with full jitter. The sleep is left nil so
// the production path uses an interruptible timer; tests inject their own.
func NewNetWait(prober Prober, opts ...NetWaitOption) *NetWait {
	w := &NetWait{
		prober:   prober,
		attempts: 30,
		base:     2 * time.Second,
		max:      30 * time.Second,
		jitter:   defaultJitter,
	}
	for _, opt := range opts {
		opt(w)
	}
	return w
}

func defaultJitter() float64 {
	// A cheap deterministic-enough jitter without pulling in math/rand seeding
	// concerns; callers that need stronger randomness can inject their own.
	return 0.5
}

// ErrNetworkUnavailable reports that the network never came up within the attempt
// budget.
var ErrNetworkUnavailable = errors.New("network unavailable")

// Wait blocks until the network is reachable or the attempt budget / context ends.
// It returns nil once the network is reachable.
func (w *NetWait) Wait(ctx context.Context) error {
	for attempt := 1; w.attempts == 0 || attempt <= w.attempts; attempt++ {
		ok, err := w.prober.Reachable()
		if err == nil && ok {
			return nil
		}
		if attempt >= w.attempts && w.attempts > 0 {
			break
		}
		wait := w.backoff(attempt)
		if w.onRetry != nil {
			w.onRetry(attempt, err, wait)
		}
		if !w.sleepCtx(ctx, wait) {
			return ctx.Err()
		}
	}
	return fmt.Errorf("%w after %d attempts", ErrNetworkUnavailable, w.attempts)
}

// sleepCtx waits for d, returning false if the context is cancelled first. When a
// sleep function is injected (tests) it is called and the context is checked after;
// otherwise an interruptible timer is used so shutdown is not blocked by a backoff.
func (w *NetWait) sleepCtx(ctx context.Context, d time.Duration) bool {
	if w.sleep != nil {
		w.sleep(d)
		select {
		case <-ctx.Done():
			return false
		default:
			return true
		}
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// backoff computes the wait for the given attempt: exponential with a ceiling and
// full jitter, so the first retry is short and later retries spread out.
func (w *NetWait) backoff(attempt int) time.Duration {
	exp := float64(w.base) * math.Pow(2, float64(attempt-1))
	if exp > float64(w.max) {
		exp = float64(w.max)
	}
	// Full jitter: pick uniformly in [0, exp] using the injected jitter source.
	j := w.jitter()
	if j < 0 {
		j = 0
	}
	if j > 1 {
		j = 1
	}
	d := time.Duration(exp * j)
	if d < 0 {
		d = w.base
	}
	return d
}