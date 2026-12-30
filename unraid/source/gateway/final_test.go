package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoadmapReasons(t *testing.T) {
	for _, tc := range []struct {
		body           string
		cause, readErr error
		want           string
	}{
		{`{"type":"message_stop"}`, nil, io.EOF, "Completed without timing data"},
		{`{"type":"response.completed"}`, nil, io.ErrUnexpectedEOF, "Completed without timing data"},
		{`{"done":true}`, nil, io.EOF, "Completed without timing data"},
		{`{"type":"response.failed"}`, nil, io.EOF, "Engine error"},
		{`{"error":{"message":"oops"}}`, nil, io.EOF, "Engine error"},
		{"", adminCancel, context.Canceled, "Cancelled by admin"},
		{"", context.Canceled, context.Canceled, "Client disconnected"},
		{"", nil, context.DeadlineExceeded, "Timed out"},
		{"", nil, io.EOF, "Missing completion marker"},
		{"", nil, errors.New("reset"), "Connection lost"},
	} {
		ctx, cancel := context.WithCancelCause(context.Background())
		if tc.cause != nil {
			cancel(tc.cause)
		}
		o := &observation{ctx: ctx, id: "test-stop", sse: true}
		if tc.body != "" {
			o.parse([]byte("data: " + tc.body))
		}
		o.finish(tc.readErr)
		o.finish(io.EOF)
		if got := results()[o.id].Status; got != tc.want {
			t.Errorf("got %s want %s", got, tc.want)
		}
		cancel(nil)
	}
}
func TestRoadmapTools(t *testing.T) {
	t.Setenv("PAIR_BUFFER_CHAT", "1")
	r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	for _, raw := range []string{`{"messages":[{"role":"assistant","tool_calls":[]},{"role":"tool","content":"hello"}],"tools":[{"type":"function"}],"stream":false}`, `{"messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}],"response_format":{"type":"json_schema"}}`} {
		var f map[string]json.RawMessage
		json.Unmarshal([]byte(raw), &f)
		if !requestProgress(r, f) || string(f["stream"]) != "true" {
			t.Fatal(raw)
		}
	}
	b, err := collectChat(strings.NewReader(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","type":"function","function":{"name":"look","arguments":"{\"x\":"}},{"index":1,"id":"b","function":{"name":"sleep","arguments":"{}"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"up","arguments":"1}"}}]},"finish_reason":"tool_calls"}]}

data: [DONE]

`))
	if err != nil || !strings.Contains(string(b), `"name":"lookup"`) || !strings.Contains(string(b), `"arguments":"{\"x\":1}"`) || !strings.Contains(string(b), `"id":"b"`) {
		t.Fatal(err, string(b))
	}
	b, err = collectChat(strings.NewReader(`data: {"choices":[{"delta":{"content":"{\"answer\":"}}]}
data: {"choices":[{"delta":{"content":"true}"},"finish_reason":"stop"}]}
data: [DONE]
`))
	if err != nil || !strings.Contains(string(b), `"content":"{\"answer\":true}"`) {
		t.Fatal(err, string(b))
	}
}
