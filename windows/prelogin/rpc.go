// SPDX-License-Identifier: Apache-2.0
//
// rpc is a minimal JSON-RPC 2.0 client over a stdio pair, matching the shared
// newline-delimited codec in upstream/services/shared/jsonrpc. The pre-login
// worker is the single owner of nvpair-ui-broker, so it originates id-bearing
// requests upward and correlates responses by id. Keeping this self-contained
// (no nvpair-shared import) keeps the module dependency-free and cross-buildable.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

// rpcMessage is one JSON-RPC 2.0 frame on the wire.
type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int            `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// rpcError is the JSON-RPC 2.0 error object.
type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("rpc error %d: %s", e.Code, e.Message) }

// rpcClient correlates requests and responses over an io.ReadWriter.
type rpcClient struct {
	rw   io.ReadWriter
	mu   sync.Mutex
	next int
	pend map[int]chan *rpcMessage
	scan *bufio.Scanner
	readMu sync.Mutex
	closed bool
}

// newRPCClient wraps rw. The reader goroutine is started lazily by Call.
func newRPCClient(rw io.ReadWriter) *rpcClient {
	sc := bufio.NewScanner(rw)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	return &rpcClient{rw: rw, pend: make(map[int]chan *rpcMessage), scan: sc}
}

// Call sends a request and waits for the matching response.
func (c *rpcClient) Call(method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.next++
	id := c.next
	ch := make(chan *rpcMessage, 1)
	c.pend[id] = ch
	c.mu.Unlock()

	var raw json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		raw = b
	}
	msg := rpcMessage{JSONRPC: "2.0", ID: &id, Method: method, Params: raw}
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	c.readMu.Lock()
	if _, err := c.rw.Write(data); err != nil {
		c.readMu.Unlock()
		return nil, err
	}
	c.readMu.Unlock()

	// Pump responses until this id arrives.
	for {
		msg, err := c.readOne()
		if err != nil {
			return nil, err
		}
		if msg == nil {
			continue
		}
		if msg.ID != nil && *msg.ID == id && msg.Method == "" {
			c.mu.Lock()
			delete(c.pend, *msg.ID)
			c.mu.Unlock()
			if msg.Error != nil {
				return nil, msg.Error
			}
			return msg.Result, nil
		}
		// Notification or another response: deliver to its waiter if present.
		if msg.ID != nil {
			c.mu.Lock()
			ch, ok := c.pend[*msg.ID]
			c.mu.Unlock()
			if ok {
				ch <- msg
			}
		}
	}
}

// readOne reads a single frame. Returns (nil, nil) on a blank line.
func (c *rpcClient) readOne() (*rpcMessage, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	for c.scan.Scan() {
		line := c.scan.Bytes()
		if len(line) == 0 {
			continue
		}
		var msg rpcMessage
		if err := json.Unmarshal(line, &msg); err != nil {
			// Recoverable bad frame: skip and keep reading.
			continue
		}
		return &msg, nil
	}
	if err := c.scan.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

// Close marks the client closed (the underlying reader hits EOF).
func (c *rpcClient) Close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
}