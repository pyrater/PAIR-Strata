// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// One caller at a time. Keep consuming notifications even when idle: the
// broker writes synchronously and must not stall on a full stdout pipe.
type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code int `json:"code"`
	} `json:"error,omitempty"`
}
type rpcClient struct {
	stdin  io.WriteCloser
	next   int
	frames chan rpcMessage
	done   chan struct{}
}

func newRPCClient(stdout io.Reader, stdin io.WriteCloser) *rpcClient {
	c := &rpcClient{stdin: stdin, frames: make(chan rpcMessage, 1), done: make(chan struct{})}
	go func() {
		defer close(c.frames)
		s := bufio.NewScanner(stdout)
		s.Buffer(nil, 32<<20)
		for s.Scan() {
			var m rpcMessage
			if json.Unmarshal(s.Bytes(), &m) != nil || m.JSONRPC != "2.0" {
				return
			}
			if m.Method != "app:ready" && (m.Method != "" || m.ID == 0) {
				continue
			}
			select {
			case c.frames <- m:
			case <-c.done:
				return
			}
		}
	}()
	return c
}
func (c *rpcClient) waitReady(ctx context.Context) error {
	select {
	case m := <-c.frames:
		var params struct {
			Version string `json:"version"`
		}
		if m.Method != "app:ready" || m.ID != 0 || json.Unmarshal(m.Params, &params) != nil || params.Version == "" {
			return fmt.Errorf("missing app:ready")
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (c *rpcClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.next++
	req := rpcMessage{JSONRPC: "2.0", ID: c.next, Method: method}
	if params != nil {
		raw, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		req.Params = raw
	}
	if err := json.NewEncoder(c.stdin).Encode(req); err != nil {
		return nil, err
	}
	for {
		select {
		case m, ok := <-c.frames:
			if !ok {
				return nil, io.EOF
			}
			if m.ID != req.ID {
				continue
			}
			if m.Error != nil {
				return nil, fmt.Errorf("%s: RPC error %d", method, m.Error.Code)
			}
			if m.Result == nil {
				return nil, fmt.Errorf("%s: missing result", method)
			}
			return m.Result, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
