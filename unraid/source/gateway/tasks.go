package main

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"time"
)

func tasksOn() bool {
	if os.Getenv("PAIR_TASKS") != "1" {
		return false
	}
	cfg := routeSettings{Tasks: defaultTasks()}
	b, _ := os.ReadFile(stateFile("routing"))
	return json.Unmarshal(b, &cfg) != nil || !cfg.Tasks.valid() || cfg.Tasks.Enabled
}
func waitInfo(id string) (waiting, bool) {
	var v waiting
	b, e := os.ReadFile(stateFile("waiting-" + id))
	ok := e == nil && json.Unmarshal(b, &v) == nil && v.ID == id
	return v, ok
}
func queueRows(rows []row) []row {
	ledger.Lock()
	ids := make([]string, 0, len(ledger.active))
	for id := range ledger.active {
		ids = append(ids, id)
	}
	ledger.Unlock()
	for _, id := range ids {
		v, ok := waitInfo(id)
		if !ok {
			continue
		}
		rows = slices.DeleteFunc(rows, func(r row) bool { return string(r["id"]) == "\""+id+"\"" })
		v.Wake = nil
		b, _ := json.Marshal(map[string]any{"state": "queued", "id": id, "runId": id, "model": v.Model, "engine": "Icarus", "createdAt": v.Since, "cancellable": true, "waiting": v})
		var entry row
		if json.Unmarshal(b, &entry) == nil {
			rows = append(rows, entry)
		}
	}
	return rows
}

// Only the gateway can send wake packets. Re-check membership, connectivity,
// configured MAC/model and pause state independently of the routing hints.
func wakeQueued(ctx context.Context, b caller) {
	id, _ := ctx.Value(jobContext{}).(string)
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			v, ok := waitInfo(id)
			if !ok {
				return
			}
			if len(v.Wake) > 0 {
				call, stop := context.WithTimeout(ctx, 4*time.Second)
				inv, ready := discover(call, b)
				members := roster(call, b)
				stop()
				cfg := rules()
				if ready && ctx.Err() == nil {
					var c routeSettings
					raw, _ := os.ReadFile(stateFile("routing"))
					json.Unmarshal(raw, &c)
					for _, node := range append(c.Order, v.Wake...) {
						rule := cfg[node]
						if slices.Contains(v.Wake, node) && members[node] && rule.Auto && slices.Contains(rule.Models, v.Model) && !online(inv, node) {
							if wakeOnce(node, rule, sendMagic) == nil {
								break
							}
						}
					}
				}
			}
			timer.Reset(15 * time.Second)
		}
	}
}
