// SPDX-License-Identifier: Apache-2.0

// Request Explorer HTTP surface. Everything is admin-only (browser session or
// bearer key), CSRF-protected for mutations, no-store, and fails closed when
// history storage is degraded. Payloads are never placed in normal logs or in
// dashboard polling responses.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// Restrict concurrent payload reads and replays, independently of inference.
var historyReaders = make(chan struct{}, 2)

// explorerDashboard serves only the Request Explorer JSON API.
func explorerDashboard(w http.ResponseWriter, r *http.Request, key string, nets []netip.Prefix) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; script-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	p := r.URL.Path

	if !strings.HasPrefix(p, "/explorer/api/") {
		apiError(w, 404, "Unknown explorer route")
		return
	}
	if !permitted(r.RemoteAddr, nets) {
		apiError(w, 403, "Network denied")
		return
	}
	if !isAdmin(r, key) {
		apiError(w, 401, "Sign in with the WebUI admin key")
		return
	}
	route := strings.TrimPrefix(p, "/explorer/api/")
	if route != "health" && route != "usage" {
		select {
		case historyReaders <- struct{}{}:
			defer func() { <-historyReaders }()
		default:
			apiError(w, 429, "History busy")
			return
		}
	}
	// Revocation must remain available even when capture is off.
	if route != "health" && route != "settings" && route != "clients" && !ready() {
		apiError(w, 503, "History unavailable")
		return
	}
	switch {
	case route == "settings" && (r.Method == http.MethodGet || r.Method == http.MethodPost):
		if r.Method == http.MethodGet || managementOrigin(w, r, nets) {
			explorerSettings(w, r)
		}
	case route == "clients" && (r.Method == http.MethodGet || r.Method == http.MethodPost):
		if r.Method == http.MethodGet || managementOrigin(w, r, nets) {
			explorerClients(w, r, key)
		}
	case route == "search" && r.Method == http.MethodPost:
		if managementOrigin(w, r, nets) {
			explorerList(w, r)
		}
	case route == "requests" && r.Method == http.MethodGet:
		explorerList(w, r)
	case route == "usage" && r.Method == http.MethodGet:
		explorerUsageHandler(w, r)
	case route == "health" && r.Method == http.MethodGet:
		jsonResponse(w, 200, explorerHealthReport())
	case route == "export" && r.Method == http.MethodGet:
		explorerExport(w, r)
	case route == "delete" && r.Method == http.MethodPost:
		if !managementOrigin(w, r, nets) {
			return
		}
		explorerDeleteHandler(w, r)
	case route == "replay" && r.Method == http.MethodPost:
		if !managementOrigin(w, r, nets) {
			return
		}
		explorerReplayHandler(w, r)
	case strings.HasPrefix(route, "requests/") && r.Method == http.MethodGet:
		explorerDetail(w, r, strings.TrimPrefix(route, "requests/"))
	default:
		apiError(w, 404, "Unknown explorer route")
	}
}

// explorerRange maps a named time range to a unix lower bound (0 = all).
func explorerRange(r *http.Request) (int64, string, error) {
	name := r.URL.Query().Get("range")
	now := time.Now().Unix()
	switch name {
	case "", "live":
		return now - 15*60, "live", nil
	case "hour":
		return now - 3600, "hour", nil
	case "day":
		return now - 86400, "day", nil
	case "week":
		return now - 7*86400, "week", nil
	case "30d":
		return now - 30*86400, "30d", nil
	case "all":
		return 0, "all", nil
	}
	return 0, name, fmt.Errorf("unknown range %q", name)
}

func explorerList(w http.ResponseWriter, r *http.Request) {
	since, name, err := explorerRange(r)
	if err != nil {
		apiError(w, 400, "Choose a time range")
		return
	}
	q := explorerQuery{
		Context:  r.Context(),
		MetaOnly: true,
		Since:    since,
		Status:   r.URL.Query().Get("status"),
		Model:    r.URL.Query().Get("model"),
		Client:   r.URL.Query().Get("client"),
		Trace:    r.URL.Query().Get("trace"),
		Text:     r.URL.Query().Get("q"),
	}
	q.Offset, _ = strconv.Atoi(r.URL.Query().Get("offset"))
	if r.Method == http.MethodPost {
		var filters struct{ Text, Trace, ClientID, Worker, Model, Sort, Order string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&filters) != nil {
			apiError(w, 400, "Invalid search")
			return
		}
		q.Text = filters.Text
		q.Trace = filters.Trace
		q.ClientID, q.Worker = filters.ClientID, filters.Worker
		if filters.Model != "" {
			q.Model = filters.Model
		}
		q.Sort, q.Order = filters.Sort, filters.Order
		switch q.Sort {
		case "", "at", "client", "worker", "input", "output", "decode", "duration", "status":
		default:
			apiError(w, 400, "Invalid sort")
			return
		}
		if q.Order != "" && q.Order != "asc" && q.Order != "desc" {
			apiError(w, 400, "Invalid order")
			return
		}
	}
	q.Limit, _ = strconv.Atoi(r.URL.Query().Get("limit"))
	if q.Limit <= 0 {
		q.Limit = 50
	}
	if q.Limit > 500 {
		q.Limit = 500
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	recs, total, err := explorerSearch(q)
	if err != nil {
		apiError(w, 503, "History unavailable: "+err.Error())
		return
	}
	items := make([]map[string]any, 0, len(recs))
	for _, rec := range recs {
		items = append(items, map[string]any{
			"id": rec.ID, "at": rec.At, "endAt": rec.EndAt, "level": rec.Level,
			"method": rec.Method, "path": rec.Path,
			"model": rec.Model, "engine": rec.Engine, "worker": rec.Worker,
			"client": rec.displayClient(), "status": rec.Status, "ok": rec.OK,
			"clientId": rec.ClientID, "sourceIP": rec.SourceIP, "keyName": rec.KeyName,
			"appId": rec.AppID, "userName": rec.UserName,
			"requestedModel": rec.RequestedModel, "actualModel": rec.ActualModel,
			"incomplete": rec.Incomplete, "truncated": rec.Truncated,
			"trace": rec.Trace, "purpose": rec.Purpose,
			"retries": rec.Retries, "affinity": rec.Affinity, "statsKnown": rec.Stats,
			"input": rec.Input, "output": rec.Output, "cached": rec.Cached,
			"first": rec.First, "ttfb": rec.TTFB, "duration": rec.Duration,
			"prefill": rec.Prefill, "decode": rec.Decode,
			"requestBytes": rec.RequestBytes, "responseBytes": rec.ResponseBytes, "source": rec.Source,
		})
	}
	jsonResponse(w, 200, map[string]any{
		"range": name, "total": total, "offset": q.Offset, "limit": q.Limit,
		"requests": items, "health": explorerHealthReport(),
	})
}

func explorerDetail(w http.ResponseWriter, r *http.Request, id string) {
	if id == "" || len(id) > 128 {
		apiError(w, 400, "Invalid request id")
		return
	}
	rec, err := explorerGet(id)
	if err != nil {
		apiError(w, 503, "History unavailable: "+err.Error())
		return
	}
	if rec == nil {
		apiError(w, 404, "Request not found")
		return
	}
	jsonResponse(w, 200, rec)
}

func explorerUsageHandler(w http.ResponseWriter, r *http.Request) {
	since, name, err := explorerRange(r)
	if err != nil {
		apiError(w, 400, "Choose a time range")
		return
	}
	group := r.URL.Query().Get("group")
	if group == "" {
		group = "node"
	}
	rows, err := explorerUsage(since, group)
	if err != nil {
		apiError(w, 400, "Choose a usage group")
		return
	}
	jsonResponse(w, 200, map[string]any{"range": name, "group": group, "rows": rows})
}

func explorerExport(w http.ResponseWriter, r *http.Request) {
	since, name, err := explorerRange(r)
	if err != nil {
		apiError(w, 400, "Choose a time range")
		return
	}
	recs, _, err := explorerSearch(explorerQuery{Since: since, MetaOnly: true})
	if err != nil {
		apiError(w, 503, "History unavailable: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="pair-explorer-export.json"`)
	enc := json.NewEncoder(w)
	fmt.Fprintf(w, `{"range":%q,"count":%d,"requests":[`, name, len(recs))
	for i, rec := range recs {
		v, e := explorerGet(rec.ID)
		if e != nil || v == nil {
			panic(http.ErrAbortHandler)
		}
		if i > 0 {
			fmt.Fprint(w, ",")
		}
		if enc.Encode(v) != nil {
			return
		}
	}
	fmt.Fprint(w, "]}")
}

func explorerDeleteHandler(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID      string `json:"id"`
		Confirm string `json:"confirm"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&body) != nil {
		apiError(w, 400, "Invalid delete request")
		return
	}
	if body.ID == "" || body.Confirm != body.ID {
		apiError(w, 400, "Confirm with the exact request id")
		return
	}

	if err := explorerDelete(body.ID); err != nil {
		apiError(w, 503, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"deleted": body.ID})
}

func explorerReplayHandler(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID      string `json:"id"`
		Confirm string `json:"confirm"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&body) != nil {
		apiError(w, 400, "Invalid replay request")
		return
	}
	if body.ID == "" || body.Confirm != body.ID {
		apiError(w, 400, "Confirm with the exact request id")
		return
	}
	rec, err := explorerGet(body.ID)
	if err != nil {
		apiError(w, 503, "History unavailable: "+err.Error())
		return
	}
	if rec == nil {
		apiError(w, 404, "Request not found")
		return
	}
	if rec.Request == "" {
		apiError(w, 422, "Recorded request body is empty")
		return
	}
	code, bodyText, err := explorerReplay(rec)
	if err != nil {
		apiError(w, 503, err.Error())
		return
	}
	jsonResponse(w, 200, map[string]any{"id": rec.ID, "status": code, "response": bodyText})
}
