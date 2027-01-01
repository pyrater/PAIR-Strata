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
	"regexp"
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
	policyOnce sync.Once
	policy     atomic.Pointer[loggingPolicy]
	registry   clientRegistry
	queue      chan *explorerRecord
	wake       chan struct{}
	dropped    atomic.Int64
	writer     sync.Mutex
	compressor *gzip.Writer
	literal    *gzip.Writer
	lower      []byte
	mu         sync.RWMutex
	index      map[string]*explorerRecord
	health     explorerHealth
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
	h.Enabled = currentPolicy().Level != "off"
	h.Pending = len(s.queue)
	h.Budget = explorerBudgetUsed.Load()
	h.Dropped = s.dropped.Load()
	h.Pressure = explorerPressureDrops.Load()
	return h
}
func explorerEnqueue(r *explorerRecord) {
	p := currentPolicy()
	if r.Level == "" {
		r.Level, r.epoch = p.Level, p.epoch
	}
	if !p.history() || r.Level != p.Level || r.epoch != p.epoch {
		explorerBudgetUsed.Add(-r.reserved)
		return
	}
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
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			explorer.writer.Lock()
			explorer.expireHistory()
			explorer.writer.Unlock()
		case <-ctx.Done():
			return
		case <-explorer.wake:
			// Coalesce a burst before starting compression. Give the gateway
			// priority for follow-up requests unless the queue is under pressure.
			if len(explorer.queue) == 0 {
				continue
			}
			if len(explorer.queue) < explorerQueueDepth/4 && explorerBudgetUsed.Load() < int64(explorerBudgetBytes/4) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(16 * time.Millisecond):
				}
			}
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
		if p := currentPolicy(); r.Level != p.Level || r.epoch != p.epoch {
			explorerBudgetUsed.Add(-r.reserved)
			s.dropped.Add(1)
			continue
		}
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
	s.initPolicy()
	s.writer.Lock()
	defer s.writer.Unlock()
	defer s.expireHistory()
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

// Sample one trigram every four bytes. A match may start at any alignment,
// so test all four phases of the query. Short queries fall back to scanning.
func signature(text []byte) (bits [32]uint64) {
	for i := 2; i < len(text); i += 4 {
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

var asciiLower = func() (table [256]byte) {
	for i := range table {
		table[i] = byte(i)
	}
	for b := byte('A'); b <= 'Z'; b++ {
		table[b] = b + 'a' - 'A'
	}
	return
}()

// Only the background writer holds this scratch buffer. Do not retain large
// outliers or payload bytes in reusable scratch after indexing.
func (s *explorerStore) fold(p []byte) []byte {
	if len(p) > 1<<20 {
		return bytes.ToLower(p)
	}
	if cap(s.lower) < len(p) {
		s.lower = make([]byte, len(p))
	}
	lower := s.lower[:len(p)]
	for i, b := range p {
		if b >= 128 {
			clear(lower[:i])
			return bytes.ToLower(p)
		}
		lower[i] = asciiLower[b]
	}
	return lower
}

// In addition to never collecting auth headers, mask common credentials
// supplied as literal inference fields. Do not mutate shared catalog bytes.
const previewLimit = 256
const credentialNames = `(?:authorization|proxy-authorization|x-api-key|api[_-]?key|password|access[_-]?token|refresh[_-]?token|cookie|client[_-]?secret|token)`

var credentialLabel = regexp.MustCompile(`(?i)` + credentialNames + `"?\s*[:=]`)
var credentialField = regexp.MustCompile(`(?i)("` + credentialNames + `"\s*:\s*)"(?:[^"\\]|\\.)*(?:"|\\?$)`)
var credentialBearer = regexp.MustCompile(`(?i)bearer[ \t]+[^"\s\\]+`)

func (r *explorerRecord) payload(side int, fallback string) []byte {
	chunks := r.chunks[side]
	var p []byte
	switch len(chunks) {
	case 0:
		p = []byte(fallback)
	case 1:
		p = chunks[0]
	default:
		p = bytes.Join(chunks, nil)
	}
	lower := explorer.fold(p)
	defer clear(lower)
	if bytes.Contains(lower, []byte("bearer ")) || bytes.Contains(lower, []byte("bearer\t")) {
		if credentialBearer.Match(p) {
			p = credentialBearer.ReplaceAll(p, []byte("Bearer [redacted]"))
			r.Redacted = true
		}
	}
	for _, hint := range []string{"key\"", "token\"", "password\"", "secret\"", "cookie\"", "authorization\""} {
		if bytes.Contains(lower, []byte(hint)) {
			if credentialField.Match(p) {
				p = credentialField.ReplaceAll(p, []byte(`${1}"[redacted]"`))
				r.Redacted = true
			}
			break
		}
	}
	if r.Redacted {
		r.Incomplete = true
		lower = bytes.ToLower(p)
	}
	for i, b := range signature(lower) {
		r.filter[i] |= b
	}
	return p
}

// One private file per exchange: bounded JSON metadata line, then gzip of
// request || response. Publish by link (never replace an existing record).
func persistExchange(r *explorerRecord) error {
	if !privatePath(explorerDir(), true) || !filepath.IsLocal(r.ID) || filepath.Base(r.ID) != r.ID {
		return unavailable
	}
	var req, resp []byte
	r.RequestPreview, r.ResponsePreview = "", ""
	switch r.Level {
	case "full":
		req, resp = r.payload(0, r.Request), r.payload(1, r.Response)
		r.RequestBytes, r.ResponseBytes = len(req), len(resp)
	case "debug":
		r.RequestPreview = previewText(r.payload(0, r.Request))
		r.ResponsePreview = previewText(r.payload(1, r.Response))
	case "detailed":
	default:
		return unavailable
	}
	// Non-catalog passthrough: inspect captured bytes only on the writer.
	if r.RequestedModel == "" && len(req) != 0 {
		var request struct{ Model string }
		if json.Unmarshal(req, &request) == nil {
			r.RequestedModel = explorerLabel(request.Model, 512)
		}
	}
	r.chunks = [2][][]byte{}
	r.Request = ""
	r.Response = ""
	if !utf8.Valid(req) || !utf8.Valid(resp) {
		r.Incomplete = true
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
	// A saturated trigram filter suggests little repetition. Avoid LZ match
	// searches for these exchanges; both paths write standard gzip members.
	pool, level := &explorer.compressor, gzip.BestSpeed
	if r.filter[0] == ^uint64(0) && r.filter[1] == ^uint64(0) {
		pool, level = &explorer.literal, gzip.HuffmanOnly
	}
	if *pool == nil {
		*pool, _ = gzip.NewWriterLevel(io.Discard, level)
	}
	z := *pool
	z.Reset(out)
	defer z.Reset(io.Discard)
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
func previewText(p []byte) string {
	return strings.ToValidUTF8(string(p[:min(len(p), previewLimit)]), "")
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
	if r.ClientID == "" {
		r.ClientID, r.SourceIP = r.Client, r.Client // 2.9.0 recorded only the direct peer.
	}
	if full {
		r.Client = r.displayClient()
	}
	r.filter = h.Filter
	r.size = st.Size()
	n, m := r.RequestBytes, r.ResponseBytes
	if r.Level == "" {
		r.Level = "full" // original 2.9.0 exchange format
	}
	if r.Level == "debug" || r.Level == "detailed" {
		n, m = 0, 0 // measured traffic bytes, not stored content
	}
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
	Context                            context.Context
	Since                              int64
	Status, Model, Client, Trace, Text string
	ClientID, Worker, Sort, Order      string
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
		if !q.matches(r) {
			continue
		}
		rows = append(rows, r)
	}
	s.mu.RUnlock()
	sort.Slice(rows, func(i, j int) bool { return q.less(rows[i], rows[j]) })
	text := strings.ToLower(q.Text)
	var phases [4][32]uint64
	for i := range phases {
		if len(text) > i {
			phases[i] = signature([]byte(text[i:]))
		}
	}
	total := 0
	var page []*explorerRecord
	for _, r := range rows {
		if q.Context != nil && q.Context.Err() != nil {
			return nil, 0, unavailable
		}
		if text != "" && !strings.Contains(strings.ToLower(strings.Join([]string{r.ID, r.Trace, r.Purpose, r.Client, r.displayClient(), r.Source, r.Worker, r.Engine, r.Model, r.RequestedModel, r.ActualModel, r.RouteReason, r.Status, r.Path, r.RequestPreview, r.ResponsePreview}, "\n")), text) {
			if !hasBits(r.filter, phases[0]) && !hasBits(r.filter, phases[1]) && !hasBits(r.filter, phases[2]) && !hasBits(r.filter, phases[3]) {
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
