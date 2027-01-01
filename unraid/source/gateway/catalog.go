// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Explicit aliases are isolated from literal model requests. The file is
// operator-owned. Neither model IDs nor request headers can select a port.
type destination struct {
	Engine, Model, Worker string
	LocalPort             int
}
type catalog map[string]destination
type targetKey struct{}

var namespaced = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,64}$`)
var badCatalog = errors.New("invalid local model catalog")

func aliases() (catalog, error) {
	if os.Getenv("PAIR_UNIFIED") != "1" {
		return nil, nil
	}
	raw, err := os.ReadFile(stateFile("catalog"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	var rules catalog
	if err != nil || json.Unmarshal(raw, &rules) != nil || len(rules) > 128 {
		return nil, badCatalog
	}
	return validateCatalog(rules)
}
func validateCatalog(rules catalog) (catalog, error) {
	if rules == nil || len(rules) > 128 {
		return nil, badCatalog
	}
	for alias, d := range rules {
		if !namespaced.MatchString(alias) || len(d.Model) == 0 || len(d.Model) > 512 || strings.ContainsAny(d.Model, "\x00\r\n") || d.Worker != "" && !namespaced.MatchString(d.Worker) {
			return nil, badCatalog
		}
		switch d.Engine {
		case "custom":
			if d.LocalPort == 18081 || d.LocalPort < 1024 || d.LocalPort > 65535 || d.Worker != "" || d.LocalPort >= 14318 && d.LocalPort <= 14323 || d.LocalPort >= 17830 && d.LocalPort <= 17840 {
				return nil, badCatalog
			}
		case "strata", "basalt", "ollama", "lmstudio", "llamacpp", "vllm", "auto":
			if d.LocalPort != 0 {
				return nil, badCatalog
			}
		default:
			return nil, badCatalog
		}
	}
	return rules, nil
}

func destinationPort(ctx context.Context, s *coreState, d destination) int64 {
	switch d.Engine {
	case "auto", "strata":
		return s.port.Load()
	case "custom":
		if int64(d.LocalPort) == s.port.Load() || !customReady(ctx, d) {
			return 0
		}
		return int64(d.LocalPort)
	}
	if s.broker == nil {
		return 0
	}
	call, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	data, err := s.broker.rpc(call, d.Engine+"-proxy:get-status", nil)
	var v struct {
		Ready bool
		Port  int64
	}
	if err != nil || json.Unmarshal(data, &v) != nil || !v.Ready || v.Port < 1024 || v.Port > 65535 {
		return 0
	}
	return v.Port
}

func catalogRequest(w http.ResponseWriter, r *http.Request, s *coreState, port int64) (*http.Request, int64, bool) {
	rules, err := aliases()
	if err != nil {
		apiError(w, 503, badCatalog.Error())
		return r, port, false
	}
	if (os.Getenv("PAIR_UNIFIED") != "1" && os.Getenv("PAIR_BUFFER_CHAT") != "1") || r.Method != "POST" {
		return r, port, true
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	r.Body.Close()
	if err != nil {
		apiError(w, 413, "Cannot read request within 32 MiB")
		return r, port, false
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	// Keep the original bytes, not the alias/stream rewrite. The catalog
	// buffer is immutable; capture charges its backing allocation once.
	ex, _ := r.Context().Value(explorerRecKey{}).(*capture)
	if ex != nil {
		ex.retainUpload(b)
	}
	var fields map[string]json.RawMessage
	var id string
	if json.Unmarshal(b, &fields) != nil || json.Unmarshal(fields["model"], &id) != nil {
		return r, port, true
	}
	if ex != nil {
		ex.rec.Model = explorerLabel(id, 512)
		ex.rec.RequestedModel = ex.rec.Model
	}
	if os.Getenv("PAIR_UNIFIED") != "1" || !strings.HasPrefix(id, "pair/") {
		if requestProgress(r, fields) {
			r = replaceBody(r, fields, true)
		}
		return r, port, true
	}
	d, ok := rules[strings.TrimPrefix(id, "pair/")]
	if !ok {
		engine, model, valid := strings.Cut(strings.TrimPrefix(id, "pair/"), "/")
		if valid && slices.Contains(standardEngines, engine) && len(model) > 0 && len(model) <= 512 && !strings.ContainsAny(model, "\r\n\x00") {
			d = destination{Engine: engine, Model: model}
			ok = true
		}
	}
	if !ok {
		apiError(w, 404, "Unknown PAIR alias")
		return r, port, false
	}
	if d.Engine == "auto" && (s.port.Load() == 0 || r.URL.Path != "/v1/chat/completions") {
		d.Engine = chooseEngine(r.Context(), s.broker, d)
	}
	if d.Engine == "custom" && tasksOn() {
		req := classify(d.Model, "", "custom", b)
		if req.label() != "text" {
			apiError(w, 422, "Unverified custom endpoint cannot accept "+req.label())
			return r, port, false
		}
	}
	if d.Engine == "custom" && r.URL.Path != "/v1/chat/completions" {
		apiError(w, 400, "Custom endpoints accept chat completions only")
		return r, port, false
	}
	next := destinationPort(r.Context(), s, d)
	if next == 0 {
		apiError(w, 503, "Selected engine unavailable")
		return r, port, false
	}
	fields["model"], _ = json.Marshal(d.Model)
	r = replaceBody(r, fields, d.Engine != "custom" && requestProgress(r, fields))
	r = r.WithContext(context.WithValue(r.Context(), targetKey{}, d))
	return r, next, true
}

func catalogResponse(resp *http.Response) error {
	d, selected := resp.Request.Context().Value(targetKey{}).(destination)
	if selected && d.Engine == "custom" {
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return errors.New("custom endpoint redirect rejected")
		}
		for k := range resp.Header {
			if strings.HasPrefix(strings.ToLower(k), "x-pair-") {
				resp.Header.Del(k)
			}
		}
		resp.Header.Del("Set-Cookie")
		resp.Header.Set("X-Pair-Served-By", fmt.Sprintf("local-custom-%d", d.LocalPort))
		resp.Header.Set("X-Pair-Engine", "custom")
	}
	if resp.Request.Method != "GET" || resp.Request.URL.Path != "/v1/models" || (resp.StatusCode != 200 && resp.StatusCode != 503 && resp.StatusCode != 502) {
		return observeResponse(resp)
	}
	rules, err := aliases()
	if err != nil || os.Getenv("PAIR_UNIFIED") != "1" {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
	resp.Body.Close()
	if err != nil || len(raw) > 8<<20 {
		return errors.New("invalid catalog response")
	}
	var doc map[string]json.RawMessage
	var models []json.RawMessage
	if resp.StatusCode != 200 {
		resp.Body = io.NopCloser(bytes.NewReader(raw))
		if len(rules) == 0 && len(appendDiscovered(resp.Request.Context(), nil)) == 0 {
			return nil
		}
		raw = []byte(`{"object":"list","data":[]}`)
		resp.StatusCode = 200
		resp.Status = "200 OK"
		resp.Header.Set("Content-Type", "application/json")
	}
	if json.Unmarshal(raw, &doc) != nil || json.Unmarshal(doc["data"], &models) != nil {
		return badCatalog
	}
	models = appendAliases(models, rules)
	models = appendDiscovered(resp.Request.Context(), models)
	doc["data"], _ = json.Marshal(models)
	raw, _ = json.Marshal(doc)
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	resp.Header.Del("ETag")
	resp.Header.Del("Content-Length")
	resp.ContentLength = int64(len(raw))
	return nil
}

func appendAliases(models []json.RawMessage, rules catalog) []json.RawMessage {
	keys := make([]string, 0, len(rules))
	for k := range rules {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		entry, _ := json.Marshal(map[string]string{"id": "pair/" + k, "object": "model", "owned_by": "pair"})
		models = append(models, entry)
	}
	return models
}

func customReady(ctx context.Context, d destination) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/v1/models", d.LocalPort), nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return false
	}
	var doc struct{ Data []struct{ ID string } }
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc) != nil {
		return false
	}
	for _, m := range doc.Data {
		if m.ID == d.Model {
			return true
		}
	}
	return false
}

var catalogLock sync.Mutex

func manageCatalog(w http.ResponseWriter, q change) {
	catalogLock.Lock()
	defer catalogLock.Unlock()
	enabled := os.Getenv("PAIR_UNIFIED") == "1"
	rules, err := aliases()
	if err != nil {
		apiError(w, 503, badCatalog.Error())
		return
	}
	if rules == nil {
		rules = catalog{}
	}
	digest := func() string { b, _ := json.Marshal(rules); return fmt.Sprintf("%x", sha256.Sum256(b)) }
	if q.Action == "save-catalog" {
		if !enabled || q.Confirm != digest() {
			apiError(w, 409, "Reload the catalog before saving")
			return
		}
		if _, err := validateCatalog(q.Catalog); err != nil {
			apiError(w, 400, badCatalog.Error())
			return
		}
		for _, d := range q.Catalog {
			if d.Engine != "custom" {
				continue
			}
			allowed := false
			for _, prev := range rules {
				if prev.Engine == "custom" && prev.LocalPort == d.LocalPort {
					allowed = true
				}
			}
			for _, port := range strings.Split(os.Getenv("PAIR_CUSTOM_PORTS"), ",") {
				if strings.TrimSpace(port) == strconv.Itoa(d.LocalPort) {
					allowed = true
				}
			}
			if !allowed {
				apiError(w, 400, "Allow this loopback port in PAIR_CUSTOM_PORTS first")
				return
			}
		}
		rules = q.Catalog
		data, _ := json.Marshal(rules)
		if len(data) > 60000 || saveJSON("catalog", data) != nil {
			apiError(w, 500, "Cannot save model aliases")
			return
		}
	}
	jsonResponse(w, 200, map[string]any{"enabled": enabled, "rules": rules, "revision": digest()})
}

type discoveredKey struct{}

var standardEngines = []string{"strata", "basalt", "ollama", "lmstudio", "llamacpp", "vllm"}

type advertised struct {
	HostUUID, IdentityVerification string
	ModelsByEngine, LoadedByEngine map[string][]string
}

func available(ctx context.Context, b caller) []advertised {
	var v struct{ Nodes []advertised }
	if b != nil {
		c, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		defer cancel()
		if raw, err := b.rpc(c, "discovery:get-nodes", nil); err == nil {
			if json.Unmarshal(raw, &v) != nil {
				v.Nodes = nil
			}
		}
	}
	var out []advertised
	for _, n := range v.Nodes {
		if n.IdentityVerification == "pinned" || n.IdentityVerification == "local" {
			out = append(out, n)
		}
	}
	for id, w := range basaltWorkers() {
		if w.State == "ready" && w.Model != "" {
			m := map[string][]string{"basalt": {w.Model}}
			out = append(out, advertised{id, "pinned", m, m})
		}
	}
	return out
}
func discoveredModels(ctx context.Context, b caller) []string {
	var ids []string
	for _, n := range available(ctx, b) {
		for _, e := range standardEngines {
			for _, models := range [][]string{n.ModelsByEngine[e], n.LoadedByEngine[e]} {
				for _, m := range models {
					if len(m) > 0 && len(m) <= 512 && len(ids) < 8192 {
						ids = append(ids, "pair/"+e+"/"+m)
					}
				}
			}
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}
func appendDiscovered(ctx context.Context, models []json.RawMessage) []json.RawMessage {
	ids, _ := ctx.Value(discoveredKey{}).([]string)
	for _, id := range ids {
		raw, _ := json.Marshal(map[string]string{"object": "model", "owned_by": "pair", "id": id})
		models = append(models, raw)
	}
	return models
}
func chooseEngine(ctx context.Context, b caller, d destination) string {
	nodes := available(ctx, b)
	pauses := workerPauses()
	for _, loaded := range []bool{true, false} {
		for _, e := range standardEngines {
			for _, n := range nodes {
				if d.Worker != "" && n.HostUUID != d.Worker {
					continue
				}
				if _, blocked := pauses[n.HostUUID]; blocked {
					continue
				}
				models := n.ModelsByEngine
				if loaded {
					models = n.LoadedByEngine
				}
				if slices.Contains(models[e], d.Model) {
					if e == "strata" || e == "basalt" {
						return "auto"
					}
					return e
				}
			}
		}
	}
	return "auto"
}
