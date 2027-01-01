// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Only this allowlist is persisted. Never serialize a request, headers, query
// string, context, error object or credentials. Payloads are inference content.
type explorerRecord struct {
	Level           string `json:"level,omitempty"`
	RequestPreview  string `json:"requestPreview,omitempty"`
	ResponsePreview string `json:"responsePreview,omitempty"`
	epoch           uint64

	requestDiagnostics
	ID            string   `json:"id"`
	At            int64    `json:"at"`
	Started       int64    `json:"startedNs"`
	EndAt         int64    `json:"endAt"`
	Trace         string   `json:"trace,omitempty"`
	Purpose       string   `json:"purpose,omitempty"`
	Method        string   `json:"method"`
	Path          string   `json:"path"`
	Model         string   `json:"model,omitempty"`
	Engine        string   `json:"engine,omitempty"`
	Worker        string   `json:"worker,omitempty"`
	Client        string   `json:"client,omitempty"`
	ClientID      string   `json:"clientId,omitempty"`
	SourceIP      string   `json:"sourceIP,omitempty"`
	KeyName       string   `json:"keyName,omitempty"`
	AppID         string   `json:"appId,omitempty"`
	UserName      string   `json:"userName,omitempty"`
	Source        string   `json:"source,omitempty"`
	Status        string   `json:"status"`
	OK            bool     `json:"ok"`
	Incomplete    bool     `json:"incomplete,omitempty"`
	Truncated     bool     `json:"truncated,omitempty"`
	Request       string   `json:"request,omitempty"`
	Response      string   `json:"response,omitempty"`
	RequestBytes  int      `json:"requestBytes"`
	ResponseBytes int      `json:"responseBytes"`
	Retries       int      `json:"retries,omitempty"`
	Stats         bool     `json:"statsKnown"`
	Affinity      bool     `json:"affinity,omitempty"`
	Retried       []string `json:"retriedFrom,omitempty"`
	Route         string   `json:"route,omitempty"`
	Target        string   `json:"requestedWorker,omitempty"`
	Redacted      bool     `json:"redacted,omitempty"`
	Input         int      `json:"input,omitempty"`
	Output        int      `json:"output,omitempty"`
	Cached        *int     `json:"cached,omitempty"`
	First         float64  `json:"first,omitempty"`
	TTFB          float64  `json:"ttfb,omitempty"`
	Duration      float64  `json:"duration,omitempty"`
	Prefill       float64  `json:"prefill,omitempty"`
	Decode        float64  `json:"decode,omitempty"`
	start         time.Time
	chunks        [2][][]byte
	reserved      int64
	filter        [32]uint64
	size          int64
}

type explorerRecKey struct{}

func explorerOn() bool { return os.Getenv("PAIR_EXPLORER") != "0" }

var explorerBudgetBytes = 128 << 20
var explorerBudgetUsed, explorerPressureDrops atomic.Int64

func explorerLabel(s string, limit int) string {
	if len(s) > limit || strings.ContainsAny(s, "<>\r\n	\x00") || strings.Contains(strings.ToLower(s), "bearer ") || credentialLabel.MatchString(s) {
		return ""
	}
	return strings.TrimSpace(s)
}

// The transport can finish reading the upload after ServeHTTP returns. Seal
// under a request-local lock; never take a storage or query lock here.
type capture struct {
	mu       sync.Mutex
	rec      *explorerRecord
	expected int64
	sealed   bool
	code     int
}

func beginCapture(r *http.Request) (*http.Request, *capture) {
	now := time.Now()
	rec := &explorerRecord{At: now.Unix(), Started: now.UnixNano(), start: now, Method: r.Method, Path: r.URL.Path, Source: "API"}
	policy := requestPolicy(r.Context())
	rec.Level, rec.epoch = policy.Level, policy.epoch
	if ip, e := netip.ParseAddrPort(r.RemoteAddr); e == nil {
		rec.Client = ip.Addr().Unmap().String()
	}
	if r.Context().Value(browserAuthKey{}) == true {
		rec.Source = "WebUI"
	}
	if r.Context().Value(replayKey{}) == true {
		rec.Source = "Replay"
	}
	if v := r.Header.Get("X-Pair-Trace"); v != "1" {
		rec.Trace = explorerLabel(v, 128)
	}
	rec.Purpose = explorerLabel(r.Header.Get("X-Pair-Purpose"), 256)
	c := &capture{rec: rec, expected: r.ContentLength}
	r = r.WithContext(context.WithValue(r.Context(), explorerRecKey{}, c))
	if r.Body != nil && os.Getenv("PAIR_UNIFIED") != "1" && os.Getenv("PAIR_BUFFER_CHAT") != "1" {
		r.Body = &explorerUpload{r.Body, c}
	}
	return r, c
}

func (c *capture) reserve(sz int64) bool {
	if explorerBudgetUsed.Add(sz) > int64(explorerBudgetBytes) {
		explorerBudgetUsed.Add(-sz)
		explorerPressureDrops.Add(1)
		c.rec.Truncated = true
		c.rec.Incomplete = true
		return false
	}
	c.rec.reserved += sz
	return true
}
func (c *capture) retainUpload(b []byte) {
	if c.rec.Level != "full" {
		c.copy(0, b)
		return
	}
	if c.reserve(int64(cap(b))) {
		c.rec.RequestBytes = len(b)
		c.rec.chunks[0] = [][]byte{b}
	}
}

type explorerUpload struct {
	io.ReadCloser
	c *capture
}

func (u *explorerUpload) Read(b []byte) (int, error) {
	n, e := u.ReadCloser.Read(b)
	u.c.copy(0, b[:n])
	return n, e
}

type explorerOutput struct {
	http.ResponseWriter
	c *capture
}

func (w *explorerOutput) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *explorerOutput) WriteHeader(code int) {
	if code >= 200 && w.c.code == 0 {
		w.c.code = code
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *explorerOutput) Write(b []byte) (int, error) {
	n, e := w.ResponseWriter.Write(b)
	w.c.copy(1, b[:n])
	return n, e
}

// Queue immutable chunks, not growing contiguous buffers. Charge allocations
// through persistence, including partial chunks and queued/failed writes.
func (c *capture) copy(side int, p []byte) {
	if len(p) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.rec
	if c.sealed || r.Truncated {
		return
	}
	if side == 1 && r.TTFB == 0 {
		r.TTFB = time.Since(r.start).Seconds()
	}
	if r.Level != "full" {
		count := &r.RequestBytes
		if side == 1 {
			count = &r.ResponseBytes
		}
		remaining := previewLimit - *count
		*count += len(p)
		if r.Level != "debug" || remaining <= 0 {
			return
		}
		p = p[:min(len(p), remaining)]
	}
	dst := &r.chunks[side]
	for len(p) > 0 {
		i := len(*dst) - 1
		if i < 0 || len((*dst)[i]) == cap((*dst)[i]) {
			sz := int64(min(32768, max(512, len(p))))
			if !c.reserve(sz) {
				return
			}
			*dst = append(*dst, make([]byte, 0, sz))
			i++
		}
		b := (*dst)[i]
		n := min(cap(b)-len(b), len(p))
		(*dst)[i] = append(b, p[:n]...)
		p = p[n:]
		if r.Level != "full" {
			continue
		}
		if side == 0 {
			r.RequestBytes += n
		} else {
			r.ResponseBytes += n
		}
	}
}
func (c *capture) complete(o *observation, status string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealed {
		return
	}
	r := c.rec
	r.Status = status
	r.OK = ok
	r.Input = o.input
	r.Output = o.output
	r.First = o.first
	r.Prefill = o.sample.Prefill
	r.Decode = o.sample.Decode
	if o.cached != nil {
		v := int(*o.cached)
		r.Cached = &v
	}
	if !ok {
		r.Incomplete = true
	}
}
func (c *capture) finish(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sealed = true
	r := c.rec
	if r.ID == "" {
		explorerBudgetUsed.Add(-r.reserved)
		return
	}
	r.EndAt = time.Now().Unix()
	r.Duration = time.Since(r.start).Seconds()
	if c.expected > 0 && int64(r.RequestBytes) != c.expected {
		r.Incomplete = true
	}
	switch {
	case ctx.Err() != nil:
		r.Status = "Cancelled"
		r.OK = false
		r.Incomplete = true
	case c.code >= 400:
		r.Status = fmt.Sprintf("HTTP %d", c.code)
		r.OK = false
	case r.Status == "" && r.ResponseBytes == 0:
		r.Status = "No response"
		r.Incomplete = true
	case r.Status == "":
		r.Status = "HTTP response"
		r.OK = true
	}
	r.finishDiagnostics()
	explorerEnqueue(r)
}

type replayKey struct{}

var replayHandler http.Handler
var replayToken string

func explorerSetReplay(h http.Handler, key string) { replayHandler = h; replayToken = key }
func explorerReplay(r *explorerRecord) (int, string, error) {
	if replayHandler == nil || r.Incomplete || r.Truncated || paths[r.Path] != "POST" || r.Method != "POST" || r.Request == "" {
		return 0, "", errors.New("not replayable")
	}
	req, err := http.NewRequestWithContext(context.WithValue(context.Background(), replayKey{}, true), "POST", r.Path, strings.NewReader(r.Request))
	if err != nil {
		return 0, "", err
	}
	req.RemoteAddr = "127.0.0.1:0"
	req.Header.Set("Authorization", "Bearer "+replayToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Pair-Trace", r.Trace)
	req.Header.Set("X-Pair-Purpose", r.Purpose)
	w := httptest.NewRecorder()
	replayHandler.ServeHTTP(w, req)
	return w.Code, w.Body.String(), nil
}
