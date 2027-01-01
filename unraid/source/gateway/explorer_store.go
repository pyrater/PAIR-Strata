// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"
)

const explorerQueueDepth = 256

var unavailable = errors.New("history unavailable")
var explorer = newExplorerStore()

type explorerStore struct {
	queue   chan *explorerRecord
	wake    chan struct{}
	dropped atomic.Int64
	writer  sync.Mutex
	mu      sync.RWMutex
	index   map[string]*explorerRecord
	health  explorerHealth
}
type explorerHealth struct {
	Loaded        bool  `json:"loaded"`
	Enabled       bool  `json:"enabled"`
	Records       int   `json:"records"`
	Disk          int64 `json:"diskBytes"`
	Pending       int   `json:"pending"`
	Budget        int64 `json:"budgetUsed"`
	Dropped       int64 `json:"dropped"`
	Pressure      int64 `json:"pressureDrops"`
	Bad           int   `json:"badRecords"`
	WriteFailures int   `json:"writeFailures"`
	Incomplete    int   `json:"incomplete"`
	LastWrite     int64 `json:"lastWrite"`
}

func newExplorerStore() *explorerStore {
	return &explorerStore{queue: make(chan *explorerRecord, explorerQueueDepth), wake: make(chan struct{}, 1), index: make(map[string]*explorerRecord)}
}
func explorerHealthReport() explorerHealth {
	s := explorer
	s.mu.RLock()
	h := s.health
	h.Records = len(s.index)
	s.mu.RUnlock()
	h.Enabled = explorerOn()
	h.Pending = len(s.queue)
	h.Budget = explorerBudgetUsed.Load()
	h.Dropped = s.dropped.Load()
	h.Pressure = explorerPressureDrops.Load()
	return h
}
func explorerEnqueue(r *explorerRecord) {
	select {
	case explorer.queue <- r:
		select {
		case explorer.wake <- struct{}{}:
		default:
		}
	default:
		r.Incomplete = true
		explorer.dropped.Add(1)
		explorerBudgetUsed.Add(-r.reserved)
	}
}
func explorerWriter(ctx context.Context) {
	explorerLoad()
	for {
		select {
		case <-ctx.Done():
			return
		case <-explorer.wake:
			explorerFlush()
		}
	}
}
func explorerFlush() {
	s := explorer
	s.writer.Lock()
	defer s.writer.Unlock()
	for n := len(s.queue); n > 0; n-- {
		r := <-s.queue
		err := persistExchange(r)
		explorerBudgetUsed.Add(-r.reserved)
		s.mu.Lock()
		if err != nil {
			s.health.WriteFailures++
			r.Incomplete = true
		} else {
			s.health.LastWrite = time.Now().Unix()
			s.index[r.ID] = r
			s.health.Disk += r.size
		}
		if r.Incomplete {
			s.health.Incomplete++
		}
		s.mu.Unlock()
	}
}
func explorerDir() string { return filepath.Join(env("PAIR_STATE_DIR", "/data"), "explorer") }
func privatePath(path string, dir bool) bool {
	st, e := os.Lstat(path)
	return e == nil && ((dir && st.IsDir()) || (!dir && st.Mode().IsRegular())) && st.Mode().Perm()&0077 == 0 && st.Sys().(*syscall.Stat_t).Uid == uint32(os.Geteuid())
}
func ready() bool {
	return explorerOn() && explorerHealthReport().Loaded && privatePath(explorerDir(), true)
}
func explorerLoad() {
	s := explorer
	s.writer.Lock()
	defer s.writer.Unlock()
	dir := explorerDir()
	if os.MkdirAll(dir, 0700) != nil || !privatePath(dir, true) {
		return
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range files {
		id, ok := strings.CutSuffix(f.Name(), ".pair")
		if !ok {
			continue
		}
		r, e := readExchange(id, false)
		if e != nil {
			s.health.Bad++
			continue
		}
		s.index[id] = r
		s.health.Disk += r.size
		if r.Incomplete {
			s.health.Incomplete++
		}
	}
	s.health.Loaded = true
}

// A compact trigram signature prunes candidates without retaining plaintext.
// Always verify hits against the original; short queries fall back to scanning.
func signature(text string) (bits [32]uint64) {
	text = strings.ToLower(text)
	for i := 2; i < len(text); i++ {
		h := (uint32(text[i-2])*65599+uint32(text[i-1]))*131 + uint32(text[i])
		bits[(h>>6)&31] |= 1 << (h & 63)
	}
	return
}
func hasBits(bits, want [32]uint64) bool {
	for i, m := range want {
		if bits[i]&m != m {
			return false
		}
	}
	return true
}

type exchangeHeader struct {
	Meta   *explorerRecord
	Filter [32]uint64
}

var compressors = sync.Pool{New: func() any { w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed); return w }}

// One private file per exchange: bounded JSON metadata line, then gzip of
// request || response. Publish by link (never replace an existing record).
func persistExchange(r *explorerRecord) error {
	if !privatePath(explorerDir(), true) || !filepath.IsLocal(r.ID) || filepath.Base(r.ID) != r.ID {
		return unavailable
	}
	req, resp := []byte(r.Request), []byte(r.Response)
	if len(r.chunks[0]) > 0 {
		req = bytes.Join(r.chunks[0], nil)
	}
	if len(r.chunks[1]) > 0 {
		resp = bytes.Join(r.chunks[1], nil)
	}
	r.chunks = [2][][]byte{}
	r.Request = ""
	r.Response = ""
	if !utf8.Valid(req) || !utf8.Valid(resp) {
		r.Incomplete = true
	}
	r.RequestBytes = len(req)
	r.ResponseBytes = len(resp)
	r.filter = signature(string(req))
	for i, b := range signature(string(resp)) {
		r.filter[i] |= b
	}
	f, e := os.CreateTemp(explorerDir(), ".capture-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	out := bufio.NewWriter(f)
	if e = json.NewEncoder(out).Encode(exchangeHeader{r, r.filter}); e != nil {
		return e
	}
	z := compressors.Get().(*gzip.Writer)
	z.Reset(out)
	defer func() { z.Reset(io.Discard); compressors.Put(z) }()
	if _, e = z.Write(req); e != nil {
		return e
	}
	if _, e = z.Write(resp); e != nil {
		return e
	}
	if e = z.Close(); e != nil {
		return e
	}
	if e = out.Flush(); e != nil {
		return e
	}
	st, e := f.Stat()
	if e != nil {
		return e
	}
	r.size = st.Size()
	if e = f.Close(); e != nil {
		return e
	}
	return os.Link(f.Name(), filepath.Join(explorerDir(), r.ID+".pair"))
}
func readExchange(id string, full bool) (*explorerRecord, error) {
	path := filepath.Join(explorerDir(), id+".pair")
	if !privatePath(path, false) {
		return nil, unavailable
	}
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, unavailable
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, unavailable
	}
	b := bufio.NewReaderSize(f, 16384)
	line, e := b.ReadSlice('\n')
	var h exchangeHeader
	if e != nil || json.Unmarshal(line, &h) != nil || h.Meta == nil || h.Meta.ID != id || h.Meta.Request != "" || h.Meta.Response != "" {
		return nil, unavailable
	}
	r := h.Meta
	r.filter = h.Filter
	r.size = st.Size()
	n, m := r.RequestBytes, r.ResponseBytes
	if n < 0 || m < 0 || n > explorerBudgetBytes || m > explorerBudgetBytes-n {
		return nil, unavailable
	}
	if full {
		z, e := gzip.NewReader(b)
		if e != nil {
			return nil, unavailable
		}
		defer z.Close()
		p, e := io.ReadAll(io.LimitReader(z, int64(n+m+1)))
		if e != nil || len(p) != n+m {
			return nil, unavailable
		}
		r.Request = string(p[:n])
		r.Response = string(p[n:])
	}
	return r, nil
}
func explorerGet(id string) (*explorerRecord, error) {
	if !ready() {
		return nil, unavailable
	}
	s := explorer
	s.mu.RLock()
	r := s.index[id]
	s.mu.RUnlock()
	if r == nil {
		return nil, nil
	}
	return readExchange(id, true)
}
func explorerDelete(id string) error {
	if !ready() {
		return unavailable
	}
	s := explorer
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, r := range s.index {
		if id == "ALL" || k == id {
			if os.Remove(filepath.Join(explorerDir(), k+".pair")) != nil {
				return unavailable
			}
			delete(s.index, k)
			s.health.Disk -= r.size
		}
	}
	return nil
}

type explorerQuery struct {
	Since                              int64
	Status, Model, Client, Trace, Text string
	Offset, Limit                      int
	MetaOnly                           bool
}

func explorerSearch(q explorerQuery) ([]*explorerRecord, int, error) {
	if !ready() {
		return nil, 0, unavailable
	}
	s := explorer
	s.mu.RLock()
	rows := make([]*explorerRecord, 0, len(s.index))
	for _, r := range s.index {
		if r.At < q.Since || q.Trace != "" && r.Trace != q.Trace || !strings.Contains(r.Model, q.Model) || !strings.Contains(r.Client, q.Client) || q.Status == "error" && r.OK || q.Status == "ok" && !r.OK || q.Status == "incomplete" && !r.Incomplete {
			continue
		}
		rows = append(rows, r)
	}
	s.mu.RUnlock()
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Started == b.Started {
			return a.ID > b.ID
		}
		return a.Started > b.Started
	})
	text := strings.ToLower(q.Text)
	want := signature(text)
	total := 0
	var page []*explorerRecord
	for _, r := range rows {
		if text != "" && !strings.Contains(strings.ToLower(strings.Join([]string{r.ID, r.Trace, r.Purpose, r.Client, r.Source, r.Worker, r.Engine, r.Model, r.Status, r.Path}, "\n")), text) {
			if !hasBits(r.filter, want) {
				continue
			}
			v, e := readExchange(r.ID, true)
			if e != nil {
				return nil, 0, e
			}
			if !strings.Contains(strings.ToLower(v.Request), text) && !strings.Contains(strings.ToLower(v.Response), text) {
				continue
			}
		}
		total++
		if total <= q.Offset || q.Limit > 0 && len(page) >= q.Limit {
			continue
		}
		if !q.MetaOnly {
			v, e := readExchange(r.ID, true)
			if e != nil {
				return nil, 0, e
			}
			r = v
		}
		page = append(page, r)
	}
	return page, total, nil
}
