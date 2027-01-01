// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type traceKey struct{}
type rates struct {
	Prefill float64 `json:"prefill"`
	Decode  float64 `json:"decode"`
	N       int     `json:"n"`
	P       int     `json:"p"`
	D       int     `json:"d"`
}

type routeResult struct {
	Status string `json:"status"`
	Worker string `json:"worker,omitempty"`
	At     int64  `json:"at"`
}

var lastResults = map[string]routeResult{}

func noteResult(id, status, worker string) {
	rateMu.Lock()
	defer rateMu.Unlock()
	if id == "" || len(id) > 140 {
		return
	}
	if _, ok := lastResults[id]; !ok && len(lastResults) >= 1024 {
		return
	}
	lastResults[id] = routeResult{status, worker, time.Now().Unix()}
}
func results() map[string]routeResult {
	rateMu.Lock()
	defer rateMu.Unlock()
	out := map[string]routeResult{}
	for id, r := range lastResults {
		if time.Now().Unix()-r.At < 3600 {
			out[id] = r
		}
	}
	return out
}

var rateMu sync.Mutex
var historyByWorker = make(map[string][]rates)

func averages() map[string]rates {
	rateMu.Lock()
	defer rateMu.Unlock()
	out := map[string]rates{}
	for id, rows := range historyByWorker {
		var avg rates
		for _, s := range rows {
			if s.Prefill > 0 {
				avg.Prefill += s.Prefill
				avg.P++
			}
			if s.Decode > 0 {
				avg.Decode += s.Decode
				avg.D++
			}
		}
		avg.N = len(rows)
		avg.Decode /= float64(max(1, avg.D))
		avg.Prefill /= float64(max(1, avg.P))
		out[id] = avg
	}
	return out
}

type observation struct {
	ctx                    context.Context
	engine, failure        string
	job                    string
	started                time.Time
	first                  float64
	model                  string
	retries, input, output int
	cached                 *float64
	affinity               bool
	ex                     *capture
	io.ReadCloser
	id                                string
	sse, skip, done, failed, finished bool
	buf                               []byte
	sample                            rates
}

func positive(a ...float64) float64 {
	for _, v := range a {
		if v > 0 && v < 1e10 {
			return v
		}
	}
	return 0
}
func (o *observation) parse(b []byte) {
	b = bytes.TrimSpace(b)
	if o.sse {
		if !bytes.HasPrefix(b, []byte("data:")) {
			return
		}
		b = bytes.TrimSpace(b[5:])
		if len(b) == 0 {
			return
		}
		if string(b) == "[DONE]" {
			o.done = true
			return
		}
		// Once TTFT is known, a text-only delta cannot update statistics.
		// Still validate JSON. Any extra field or nested quote needs the full parser.
		if o.first > 0 && textOnlyDelta(b) {
			return
		}
	}
	type fields map[string]float64
	var v struct {
		Type, Status string
		Model        json.RawMessage
		Settings     json.RawMessage `json:"generation_settings"`
		Done         bool
		Error        any
		Timings      json.RawMessage
		Usage        struct {
			Timings json.RawMessage
			Queue   json.RawMessage `json:"queue_time"`
			Input   float64         `json:"prompt_tokens"`
			Output  float64         `json:"completion_tokens"`
			Details struct {
				Cached *float64 `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		}
		Choices []struct {
			Delta struct {
				ToolCalls          []json.RawMessage `json:"tool_calls"`
				Content, Reasoning string
				ReasoningContent   string `json:"reasoning_content"`
			}
			Finish string `json:"finish_reason"`
		}
	}
	if json.Unmarshal(b, &v) != nil {
		o.failed = true
		o.failure = "Invalid response"
		return
	}
	if o.ex != nil {
		o.ex.rec.reported(v.Model, v.Settings, v.Usage.Queue)
	}
	if v.Done || v.Type == "message_stop" || v.Type == "response.completed" || v.Status == "completed" {
		o.done = true
	}
	if v.Type == "response.incomplete" || v.Status == "incomplete" {
		o.failed = true
		o.failure = "Incomplete response"
		return
	}
	if v.Error != nil || v.Type == "error" || v.Type == "response.failed" || v.Status == "failed" {
		o.failure = "Engine error"
		o.failed = true
		return
	}
	if o.sse && o.first == 0 && !o.started.IsZero() && len(v.Choices) > 0 {
		d := v.Choices[0].Delta
		if len(d.ToolCalls) > 0 || d.Content != "" || d.Reasoning != "" || d.ReasoningContent != "" {
			o.first = time.Since(o.started).Seconds()
		}
	}
	o.input = max(o.input, int(v.Usage.Input))
	o.output = max(o.output, int(v.Usage.Output))
	if v.Usage.Details.Cached != nil {
		o.cached = v.Usage.Details.Cached
	}
	if !o.sse || len(v.Choices) > 0 && v.Choices[0].Finish != "" {
		o.done = true
	}
	for _, raw := range []json.RawMessage{v.Usage.Timings, v.Timings} {
		if len(raw) == 0 {
			continue
		}
		var t fields
		_ = json.Unmarshal(raw, &t)
		if o.ex != nil {
			o.ex.rec.timing(raw)
		}
		fresh, ok := t["prompt_n"]
		if !ok {
			fresh = v.Usage.Input
			if o.cached != nil {
				fresh -= *o.cached
			}
		}
		if !ok || fresh > 0 {
			o.sample.Prefill = positive(t["prompt_per_second"], t["prefill_per_second"], t["prefill_tps"], fresh*1000/positive(t["prompt_ms"], t["prefill_ms"]), o.sample.Prefill)
		}
		o.sample.Decode = positive(t["predicted_per_second"], t["decode_per_second"], t["decode_tps"], positive(t["predicted_n"], v.Usage.Output)*1000/positive(t["predicted_ms"], t["decode_ms"]), o.sample.Decode)
	}
}

func textOnlyDelta(b []byte) bool {
	text, ok := bytes.CutPrefix(b, []byte(`{"choices":[{"delta":{"content":"`))
	if !ok {
		return false
	}
	text, ok = bytes.CutSuffix(text, []byte(`"}}]}`))
	if !ok || bytes.IndexByte(text, '"') >= 0 {
		return false
	}
	// The envelope is exact. An unescaped JSON string can contain any
	// non-control byte except a quote or backslash. Leave all escape
	// sequences to the standard validator, including incomplete escapes.
	for _, c := range text {
		if c < 0x20 {
			return false
		}
		if c == '\\' {
			return json.Valid(b)
		}
	}
	return true
}

// Observe each response while passing bytes straight through to the client.
func (o *observation) Read(b []byte) (int, error) {
	n, err := o.ReadCloser.Read(b)
	if o.finished {
		return n, err
	}
	for data := b[:n]; len(data) > 0; {
		i := -1
		if o.sse {
			i = bytes.IndexByte(data, '\n')
		}
		end := i
		if end < 0 {
			end = len(data)
		}
		if len(o.buf)+end > 2<<20 {
			o.failure = "Response exceeds statistics limit"
			o.skip = true
			o.failed = true
		}
		if !o.skip {
			o.buf = append(o.buf, data[:end]...)
		}
		if i < 0 {
			break
		}
		if !o.skip {
			o.parse(o.buf)
		}
		o.buf = o.buf[:0]
		o.skip = false
		data = data[i+1:]
	}
	if err != nil {
		if len(o.buf) > 0 && !o.skip {
			o.parse(o.buf)
		}
		o.finish(err)
	}
	return n, err
}
func (o *observation) finish(err error) {
	if o.finished {
		return
	}
	o.finished = true
	status := "Completed"
	var ne net.Error
	var cause error
	if o.ctx != nil {
		cause = context.Cause(o.ctx)
	}
	switch {
	case o.failed:
		status = o.failure
		if status == "" {
			status = "Response error"
		}
	case o.done:
	case errors.Is(cause, adminCancel):
		status = "Cancelled by admin"
	case errors.Is(cause, context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout():
		status = "Timed out"
	case errors.Is(cause, context.Canceled) || errors.Is(err, context.Canceled):
		status = "Client disconnected"
	case err == io.EOF:
		status = "Missing completion marker"
	default:
		status = "Connection lost"
	}
	ok := status == "Completed"
	o.record(ok)
	history := requestPolicy(o.ctx).history()
	if history {
		saveJobStats(o)
	}
	switch {
	case !ok:
	case o.sample.Prefill <= 0 && o.sample.Decode <= 0:
		status = "Completed without timing data"
	case o.sample.Prefill <= 0:
		status = "Completed without prefill timing"
	case o.sample.Decode <= 0:
		status = "Completed without decode timing"
	}
	if history {
		noteResult(o.id, status, "")
	}
	if o.ex != nil {
		o.ex.complete(o, status, ok)
	}
	if history && ok && (o.sample.Prefill > 0 || o.sample.Decode > 0) {
		rateMu.Lock()
		rows := append(historyByWorker[o.id], o.sample)
		historyByWorker[o.id] = rows[max(0, len(rows)-20):]
		rateMu.Unlock()
		select {
		case notifyRates <- struct{}{}:
		default:
		}
	}
	o.buf = nil
}
func (o *observation) Close() error {
	if !o.finished {
		o.finish(io.ErrUnexpectedEOF)
	}
	return o.ReadCloser.Close()
}
func observeResponse(r *http.Response) error {
	retried := r.Header.Get("X-Pair-Retried")
	r.Header.Del("X-Pair-Retried")
	stats := r.Header.Get("X-Pair-Stats")
	r.Header.Del("X-Pair-Stats")
	engine := r.Header.Get("X-Pair-Engine")
	id, e := url.PathUnescape(r.Header.Get("X-Pair-Served-By"))
	ex, _ := r.Request.Context().Value(explorerRecKey{}).(*capture)
	if ex != nil {
		ex.routing(id, engine, stats, retried)
	}
	if r.Request.Context().Value(traceKey{}) != true {
		r.Header.Del("X-Pair-Served-By")
		r.Header.Del("X-Pair-Engine")
	}
	if e != nil || id == "" || len(id) > 128 || r.Request.Method != "POST" {
		return nil
	}
	if engine == "basalt" {
		id += "#basalt"
	}
	policy := requestPolicy(r.Request.Context())
	if policy.Level == "off" || !policy.history() && r.StatusCode != 200 {
		return nil
	}
	if !policy.history() {
		retried = ""
	}
	for _, raw := range strings.Split(retried, ",") {
		if prev, err := url.QueryUnescape(raw); err == nil && prev != "" && prev != id {
			noteResult(prev, "Retried on", id)
		}
	}
	if r.StatusCode != 200 {
		label := fmt.Sprintf("HTTP %d", r.StatusCode)
		if r.StatusCode == 408 || r.StatusCode == 504 {
			label = "Timed out · " + label
		} else if r.StatusCode >= 500 {
			label = "Engine or proxy error · " + label
		}
		noteResult(id, label, "")
		return nil
	}
	if enc := r.Header.Get("Content-Encoding"); enc != "" && enc != "identity" {
		if policy.history() {
			noteResult(id, "Encoded response · timing unavailable", "")
		}
		return nil
	}
	o := &observation{ctx: r.Request.Context(), engine: engine, ReadCloser: r.Body, id: id, sse: strings.Contains(r.Header.Get("Content-Type"), "text/event-stream")}
	o.started, _ = r.Request.Context().Value(startedKey{}).(time.Time)
	o.job, _ = r.Request.Context().Value(jobContext{}).(string)
	o.ex = ex
	fmt.Sscan(stats, &o.model, &o.retries, &o.affinity)
	r.Body = o
	return nil
}

// Share only numeric summaries with the authenticated cluster badge endpoint.
// A slow filesystem never blocks an inference stream.
var notifyRates = make(chan struct{}, 1)

func publishRates() {
	dir := env("PAIR_STATE_DIR", "/data")
	for range notifyRates {
		_ = persistPerformance(false)
		rows := map[string]string{}
		for id, v := range averages() {
			format := func(n float64) string {
				if n <= 0 {
					return "—"
				}
				return fmt.Sprintf("%.1f", n)
			}
			rows["avg:"+id] = "Avg prefill " + format(v.Prefill) + " · Decode " + format(v.Decode) + " tok/s"
		}
		raw, _ := json.Marshal(rows)
		f, err := os.CreateTemp(dir, ".speeds-*")
		if err != nil {
			continue
		}
		_, e := f.Write(raw)
		if f.Close() == nil && e == nil {
			os.Rename(f.Name(), filepath.Join(dir, "worker-speeds.json"))
		}
		os.Remove(f.Name())
	}
}
