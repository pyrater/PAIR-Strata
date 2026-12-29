// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type traceKey struct{}
type rates struct {
	Prefill float64 `json:"prefill"`
	Decode  float64 `json:"decode"`
	N       int     `json:"n"`
	P       int     `json:"p"`
	D       int     `json:"d"`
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
		if string(b) == "[DONE]" {
			o.done = true
			return
		}
	}
	type fields map[string]float64
	var v struct {
		Error   any
		Timings json.RawMessage
		Usage   struct {
			Timings json.RawMessage
			Input   float64 `json:"prompt_tokens"`
			Output  float64 `json:"completion_tokens"`
			Details struct {
				Cached float64 `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		}
		Choices []struct {
			Finish string `json:"finish_reason"`
		}
	}
	if json.Unmarshal(b, &v) != nil || v.Error != nil {
		o.failed = true
		return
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
		fresh, ok := t["prompt_n"]
		if !ok {
			fresh = v.Usage.Input - v.Usage.Details.Cached
		}
		if !ok || fresh > 0 {
			o.sample.Prefill = positive(t["prompt_per_second"], t["prefill_per_second"], t["prefill_tps"], fresh*1000/positive(t["prompt_ms"], t["prefill_ms"]), o.sample.Prefill)
		}
		o.sample.Decode = positive(t["predicted_per_second"], t["decode_per_second"], t["decode_tps"], positive(t["predicted_n"], v.Usage.Output)*1000/positive(t["predicted_ms"], t["decode_ms"]), o.sample.Decode)
	}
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
		o.finished = true
		if len(o.buf) > 0 && !o.skip {
			o.parse(o.buf)
		}
		if err == io.EOF && o.done && !o.failed && (o.sample.Prefill > 0 || o.sample.Decode > 0) {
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
	return n, err
}
func observeResponse(r *http.Response) error {
	id, e := url.PathUnescape(r.Header.Get("X-Pair-Served-By"))
	if r.Request.Context().Value(traceKey{}) != true {
		r.Header.Del("X-Pair-Served-By")
	}
	if e != nil || id == "" || len(id) > 128 || r.StatusCode != 200 || r.Request.Method != "POST" || r.Header.Get("Content-Encoding") != "" {
		return nil
	}
	r.Body = &observation{ReadCloser: r.Body, id: id, sse: strings.Contains(r.Header.Get("Content-Type"), "text/event-stream")}
	return nil
}

// Share only numeric summaries with the authenticated cluster badge endpoint.
// A slow filesystem never blocks an inference stream.
var notifyRates = make(chan struct{}, 1)

func publishRates() {
	dir := env("PAIR_STATE_DIR", "/data")
	for range notifyRates {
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
