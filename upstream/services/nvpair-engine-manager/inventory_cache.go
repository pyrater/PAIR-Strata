// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"
)

type inventoryCache struct {
	sync.Mutex
	wait       chan struct{}
	data       json.RawMessage
	err        error
	expiry     time.Time
	generation uint64
}

func (c *inventoryCache) reset() {
	c.Lock()
	defer c.Unlock()
	c.generation++
	c.expiry = time.Time{}
}

func (c *inventoryCache) read(ctx context.Context, scan func() (json.RawMessage, error)) (json.RawMessage, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c.Lock()
		if time.Now().Before(c.expiry) {
			raw, err := slices.Clone(c.data), c.err
			c.Unlock()
			return raw, err
		}
		if wait := c.wait; wait != nil {
			c.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		c.wait = make(chan struct{})
		generation := c.generation
		c.Unlock()
		raw, err := scan()
		if err == nil {
			raw, err = completeModels(raw)
		}
		c.Lock()
		if generation == c.generation && ctx.Err() == nil {
			c.data, c.err = slices.Clone(raw), err
			ttl := time.Minute
			if err != nil {
				ttl = 3 * time.Second
			}
			c.expiry = time.Now().Add(ttl)
		}
		close(c.wait)
		c.wait = nil
		c.Unlock()
		return raw, err
	}
}

func completeModels(raw json.RawMessage) (json.RawMessage, error) {
	var doc map[string]json.RawMessage
	var rows []json.RawMessage
	bad := errors.New("unreadable Strata inventory")
	if json.Unmarshal(raw, &doc) != nil || json.Unmarshal(doc["models"], &rows) != nil || rows == nil {
		return nil, bad
	}
	keep := rows[:0]
	for _, row := range rows {
		var m struct {
			ID, Status          string
			Complete, Installed *bool
			Incomplete          bool
		}
		if json.Unmarshal(row, &m) != nil || m.ID == "" {
			return nil, bad
		}
		if m.Incomplete || m.Complete != nil && !*m.Complete || m.Installed != nil && !*m.Installed || slices.Contains([]string{"incomplete", "partial", "downloading", "failed"}, m.Status) {
			continue
		}
		keep = append(keep, row)
	}
	doc["models"], _ = json.Marshal(keep)
	return json.Marshal(doc)
}
