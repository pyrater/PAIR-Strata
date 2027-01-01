// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"

	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Only serve dashboard assets. Reject symlinks and special files.
func serveUI(w http.ResponseWriter, path string) {
	name, mime := "index.html", "text/html; charset=utf-8"
	switch path {
	case "/app.js":
		name, mime = "app.js", "text/javascript; charset=utf-8"
	case "/style.css":
		name, mime = "style.css", "text/css; charset=utf-8"
	}
	file, err := os.OpenFile(filepath.Join(env("PAIR_UI_DIR", "/pair/webui"), name), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		http.Error(w, "Cannot open "+name+". Check the /webui mount and permissions.", 503)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	const limit = 4 << 20
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		http.Error(w, "Invalid UI file", 503)
		return
	}
	content, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(content) > limit {
		http.Error(w, "Cannot read UI file", 503)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Write(content)
}

type caller interface {
	rpc(context.Context, string, any) (json.RawMessage, error)
}
type row map[string]json.RawMessage

func pick(r row, fields ...string) row {
	out := row{}
	for _, f := range fields {
		if v, ok := r[f]; ok {
			out[f] = v
		}
	}
	return out
}
func dashboard(b caller, s *coreState, key string, nets []netip.Prefix, next http.Handler) http.Handler {

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, browserPath) {
			if strings.HasPrefix(r.URL.Path, browserPath+"explorer/api/") {
				w.Header().Set("Cache-Control", "no-store")
			}
			r = browserSession(w, r, nets, key)
			if r == nil {
				return
			}
		}
		p := r.URL.Path
		if strings.HasPrefix(p, "/explorer/api/") {
			explorerDashboard(w, r, key, nets)
			return
		}
		if p == "/manage" {
			manage(w, r, b, nets, key)
			return
		}
		if p != "/style.css" && p != "/" && p != "/app.js" && p != "/performance" && p != "/overview" {
			next.ServeHTTP(w, r)
			return
		}
		if !permitted(r.RemoteAddr, nets) {
			apiError(w, 403, "Network denied")
			return
		}
		if r.Method != "GET" {
			apiError(w, 405, "GET only")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; script-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		if p != "/performance" && p != "/overview" {
			serveUI(w, p)
			return
		}
		if !isAdmin(r, key) {
			apiError(w, 401, "Sign in with the WebUI admin key")
			return
		}
		if p == "/performance" {
			performance(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		result := map[string]any{"ready": s.port.Load() != 0, "version": version, "management": true}
		result["desktopVersion"] = desktopVersion
		workers := basaltWorkers()
		result["basalt"] = workers
		result["workerPauses"] = workerPauses()
		result["workerSpeeds"] = averages()
		result["workerResults"] = results()
		for _, q := range []struct {
			name, method, field string
			fields              []string
		}{
			{"nodes", "discovery:get-nodes", "nodes", []string{"id", "hostUuid", "discoveryRecordId", "identityVerification", "name", "ipAddress", "modelsByEngine", "loadedByEngine"}},
			{"members", "nodes:get-initial", "nodes", []string{"nodeUuid", "name", "ipAddress", "state", "joinedAt", "port"}},
			{"targets", "strata-proxy:nodes/list", "nodes", []string{"id", "host", "ip", "models"}},
			{"jobs", "workloads:get-initial", "workloads", []string{"id", "runId", "seq", "model", "engine", "state", "scheduledOn", "createdAt", "startedAt", "completedAt", "originatedFrom"}},
		} {
			data, err := b.rpc(ctx, q.method, nil)
			var raw map[string]json.RawMessage
			if err != nil || json.Unmarshal(data, &raw) != nil {
				continue
			}
			var rows []row
			if json.Unmarshal(raw[q.field], &rows) != nil {
				continue
			}
			if q.name == "jobs" {
				rows = recentJobs(rows)
			}
			out := []row{}
			for _, item := range rows {
				x := pick(item, q.fields...)
				if q.name == "jobs" {
					addJobStats(x)
				}
				if q.name == "nodes" {
					var info row
					if json.Unmarshal(item["info"], &info) == nil {
						x["info"], _ = json.Marshal(pick(info, "GPUs", "cpu", "memory", "telemetryValid", "msSince"))
					}
				}
				out = append(out, x)
			}
			if q.name == "jobs" {
				out = queueRows(out)
				annotateRequesters(out)
			}
			result[q.name] = out
		}
		result["previousCaps"] = previousCaps(result, workers)
		jsonResponse(w, 200, result)
	})
}

// Keep all pending work, plus the latest 100 jobs per terminal state.
func recentJobs(rows []row) []row {
	counts := map[string]int{}
	start := len(rows)
	for i := len(rows) - 1; i >= 0; i-- {
		var state string
		if json.Unmarshal(rows[i]["state"], &state) != nil {
			continue
		}
		switch state {
		case "queued", "running", "pending", "started", "streaming":
		case "completed", "cancelled", "failed":
			counts[state]++
			if counts[state] > 100 {
				continue
			}
		default:
			continue
		}
		start--
		rows[start] = rows[i]
	}
	return rows[start:]
}
