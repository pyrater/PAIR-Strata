// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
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
	for alias, d := range rules {
		if !namespaced.MatchString(alias) || len(d.Model) == 0 || len(d.Model) > 512 || strings.ContainsAny(d.Model, "\x00\r\n") || d.Worker != "" && !namespaced.MatchString(d.Worker) {
			return nil, badCatalog
		}
		switch d.Engine {
		case "custom":
			if d.LocalPort < 1024 || d.LocalPort > 65535 || d.Worker != "" || d.LocalPort >= 14318 && d.LocalPort <= 14323 || d.LocalPort >= 17830 && d.LocalPort <= 17840 {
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
	case "auto", "basalt", "strata":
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
	if len(rules) == 0 || r.Method != "POST" {
		return r, port, true
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	r.Body.Close()
	if err != nil {
		apiError(w, 413, "Cannot read request within 32 MiB")
		return r, port, false
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	var fields map[string]json.RawMessage
	var id string
	if json.Unmarshal(b, &fields) != nil || json.Unmarshal(fields["model"], &id) != nil || !strings.HasPrefix(id, "pair/") {
		return r, port, true
	}
	d, ok := rules[strings.TrimPrefix(id, "pair/")]
	if !ok {
		apiError(w, 404, "Unknown PAIR alias")
		return r, port, false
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
	b, _ = json.Marshal(fields)
	r.Body = io.NopCloser(bytes.NewReader(b))
	r.ContentLength = int64(len(b))
	r.GetBody = nil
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
	if resp.Request.Method != "GET" || resp.Request.URL.Path != "/v1/models" || resp.StatusCode != 200 {
		return observeResponse(resp)
	}
	rules, err := aliases()
	if err != nil || len(rules) == 0 {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
	resp.Body.Close()
	if err != nil || len(raw) > 8<<20 {
		return errors.New("invalid catalog response")
	}
	var doc map[string]json.RawMessage
	var models []json.RawMessage
	if json.Unmarshal(raw, &doc) != nil || json.Unmarshal(doc["data"], &models) != nil {
		return badCatalog
	}
	models = appendAliases(models, rules)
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
