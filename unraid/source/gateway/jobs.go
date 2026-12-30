// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

var adminCancel = errors.New("cancelled by administrator")

type jobContext struct{}
type jobStats struct {
	Input, Output, Retries          int
	Prefill, Decode, First, Seconds float64
	Worker                          string
	Affinity                        bool
}

var ledger = struct {
	sync.Mutex
	active map[string]context.CancelCauseFunc
	recent map[string]jobStats
	order  []string
}{active: make(map[string]context.CancelCauseFunc), recent: make(map[string]jobStats)}

func trackJob(ctx context.Context) (context.Context, func()) {
	var nonce [16]byte
	rand.Read(nonce[:])
	id := "gw-" + hex.EncodeToString(nonce[:])
	ctx, cancel := context.WithCancelCause(context.WithValue(ctx, jobContext{}, id))
	ledger.Lock()
	ledger.active[id] = cancel
	ledger.Unlock()
	return ctx, func() { ledger.Lock(); delete(ledger.active, id); ledger.Unlock(); cancel(nil) }
}

func stopJob(id string) bool {
	ledger.Lock()
	cancel := ledger.active[id]
	delete(ledger.active, id)
	ledger.Unlock()
	if cancel == nil {
		return false
	}
	cancel(adminCancel)
	return true
}

func saveJobStats(o *observation) {
	if o.job == "" {
		return
	}
	ledger.Lock()
	defer ledger.Unlock()
	ledger.recent[o.job] = jobStats{o.input, o.output, o.retries, o.sample.Prefill, o.sample.Decode, o.first, time.Since(o.started).Seconds(), o.id, o.affinity}
	ledger.order = append(ledger.order, o.job)
	if len(ledger.order) > 300 {
		delete(ledger.recent, ledger.order[0])
		ledger.order = ledger.order[1:]
	}
}

func addJobStats(x row) {
	var id string
	if json.Unmarshal(x["id"], &id) != nil {
		return
	}
	ledger.Lock()
	defer ledger.Unlock()
	if v, ok := ledger.recent[id]; ok {
		x["stats"], _ = json.Marshal(v)
	}
	if ledger.active[id] != nil {
		x["cancellable"] = json.RawMessage("true")
	}
}
