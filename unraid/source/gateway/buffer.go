// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
)

type bufferedChat struct{}

// Ask PAIR for streaming output on chat completions so it can observe
// when generation actually starts. Preserve all other request dialects.
func requestProgress(r *http.Request, fields map[string]json.RawMessage) bool {
	if r.URL.Path != "/v1/chat/completions" || os.Getenv("PAIR_BUFFER_CHAT") != "1" || (fields["stream"] != nil && !bytes.Equal(fields["stream"], []byte("false"))) {
		return false
	}
	for _, k := range []string{"audio", "modalities", "logprobs", "stream_options", "prediction", "extra_body"} {
		if _, present := fields[k]; present {
			return false
		}
	}
	var msgs []json.RawMessage
	if raw := fields["n"]; raw != nil && string(raw) != "1" {
		return false
	}
	if json.Unmarshal(fields["messages"], &msgs) != nil || len(msgs) == 0 {
		return false
	}
	fields["stream"] = json.RawMessage("true")
	fields["stream_options"] = json.RawMessage(`{"include_usage":true}`)
	return true
}
func replaceBody(r *http.Request, fields map[string]json.RawMessage, buffer bool) *http.Request {
	raw, _ := json.Marshal(fields)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	r.GetBody = nil
	r.ContentLength = int64(len(raw))
	if buffer {
		return r.WithContext(context.WithValue(r.Context(), bufferedChat{}, true))
	}
	return r
}
func gatewayResponse(resp *http.Response) error {
	if err := catalogResponse(resp); err != nil {
		return err
	}
	if resp.Request.Context().Value(bufferedChat{}) != true || resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		return nil
	}
	data, err := collectChat(resp.Body)
	if err != nil {
		return err
	}
	resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(data))
	resp.ContentLength = int64(len(data))
	resp.TransferEncoding = nil
	resp.Header.Set("Content-Type", "application/json")
	for _, k := range []string{"Content-Length", "ETag", "Content-Encoding", "Transfer-Encoding"} {
		resp.Header.Del(k)
	}
	return nil
}
func collectChat(body io.Reader) ([]byte, error) {
	bad := errors.New("incomplete or invalid buffered chat stream")
	limited := &io.LimitedReader{R: body, N: 64 << 20}
	scan := bufio.NewScanner(limited)
	scan.Buffer(nil, 2<<20)
	result := map[string]any{"object": "chat.completion"}
	fragments := map[string]*strings.Builder{}
	message := map[string]any{"role": "assistant", "content": nil}
	choice := map[string]any{"index": 0, "message": message, "logprobs": nil}
	done := false
	calls := map[int]*toolParts{}
	var legacy toolParts
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(line[5:])
		if data == "[DONE]" {
			done = true
			continue
		}
		var chunk map[string]json.RawMessage
		if data == "" {
			continue
		}
		if done || json.Unmarshal([]byte(data), &chunk) != nil || (chunk["error"] != nil && string(chunk["error"]) != "null") {
			return nil, bad
		}
		for k, v := range chunk {
			if k != "choices" && k != "object" && string(v) != "null" {
				result[k] = v
			}
		}
		var choices []struct {
			Index  int
			Delta  map[string]any
			Finish string `json:"finish_reason"`
		}
		if raw := chunk["choices"]; raw != nil && json.Unmarshal(raw, &choices) != nil {
			return nil, bad
		}
		if len(choices) == 0 {
			continue
		}
		c := choices[0]
		if len(choices) > 1 || c.Index != 0 {
			return nil, bad
		}
		if c.Finish != "" {
			choice["finish_reason"] = c.Finish
		}
		for k, v := range c.Delta {
			if v == nil {
				continue
			}
			if k == "role" {
				message[k] = v
				continue
			}
			if k == "tool_calls" {
				parts, ok := v.([]any)
				if !ok {
					return nil, bad
				}
				for _, part := range parts {
					item, ok := part.(map[string]any)
					if !ok {
						return nil, bad
					}
					idx, ok := item["index"].(float64)
					if !ok || idx < 0 || idx >= 128 || float64(int(idx)) != idx {
						return nil, bad
					}
					i := int(idx)
					if calls[i] == nil {
						calls[i] = new(toolParts)
					}
					if !calls[i].add(item) {
						return nil, bad
					}
				}
				continue
			}
			if k == "function_call" {
				if !legacy.add(map[string]any{"function": v}) {
					return nil, bad
				}
				continue
			}
			s, ok := v.(string)
			if !ok {
				return nil, bad
			}
			if fragments[k] == nil {
				fragments[k] = new(strings.Builder)
			}
			fragments[k].WriteString(s)
		}
	}
	if scan.Err() != nil || limited.N == 0 || choice["finish_reason"] == nil {
		return nil, bad
	}
	for k, b := range fragments {
		message[k] = b.String()
	}
	if len(calls) > 0 {
		out := make([]any, len(calls))
		for i := range out {
			a := calls[i]
			if a == nil || a.name.Len() == 0 || a.id == "" {
				return nil, bad
			}
			out[i] = map[string]any{"id": a.id, "type": "function", "function": a.function()}
		}
		message["tool_calls"] = out
	}
	if legacy.name.Len() > 0 {
		message["function_call"] = legacy.function()
	}
	if choice["finish_reason"] == "tool_calls" && len(calls) == 0 {
		return nil, bad
	}
	result["choices"] = []any{choice}
	return json.Marshal(result)
}

type toolParts struct {
	id         string
	name, args strings.Builder
}

func (p *toolParts) add(delta map[string]any) bool {
	if kind, ok := delta["type"]; ok && kind != nil && kind != "function" {
		return false
	}
	if id, ok := delta["id"].(string); ok && id != "" {
		if p.id != "" && id != p.id {
			return false
		}
		p.id = id
	}
	if delta["function"] == nil {
		return true
	}
	f, ok := delta["function"].(map[string]any)
	if !ok {
		return false
	}
	for k, b := range map[string]*strings.Builder{"name": &p.name, "arguments": &p.args} {
		if f[k] == nil {
			continue
		}
		s, ok := f[k].(string)
		if !ok {
			return false
		}
		b.WriteString(s)
	}
	return true
}
func (p *toolParts) function() map[string]string {
	return map[string]string{"name": p.name.String(), "arguments": p.args.String()}
}
