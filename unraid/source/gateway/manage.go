// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func adminPath() string { return filepath.Join(env("PAIR_STATE_DIR", "/data"), "admin-key") }

type change struct {
	Preset                                               *presetOptions
	Tasks                                                *queuePolicy
	Catalog                                              catalog
	CacheAware                                           *bool
	Auto                                                 bool
	Mode                                                 string
	Order                                                []string
	Level, Confirm, Action, Node, Engine, Address, Model string
	Revision                                             uint64
	Settings                                             *struct {
		ServerPort  int    `json:"serverPort"`
		ProxyPort   int    `json:"proxyPort"`
		LaunchText  string `json:"launchText"`
		ModelSource string `json:"modelSource,omitempty"`
	}
	RequestID string
}

func managementOrigin(w http.ResponseWriter, r *http.Request, nets []netip.Prefix) bool {
	if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" || !permitted(r.RemoteAddr, nets) {
		apiError(w, 403, "Use a permitted browser connection")
		return false
	}
	scheme := "https"
	if r.TLS == nil {
		scheme = "http"
		addr, err := netip.ParseAddrPort(r.RemoteAddr)
		host, _, _ := net.SplitHostPort(r.Host)
		local := addr.Addr().Unmap().IsLoopback() && (host == "localhost" || host == "127.0.0.1" || host == "::1")
		lan := r.Host == "192.168.2.4:17840" && netip.MustParsePrefix("192.168.2.0/24").Contains(addr.Addr().Unmap()) && r.Header.Get("Forwarded") == "" && r.Header.Get("X-Forwarded-For") == "" && r.Header.Get("X-Real-IP") == ""
		if err != nil || (!local && !lan) {
			apiError(w, 403, "Open http://192.168.2.4:17840 directly from the home LAN")
			return false
		}
	}
	if r.Header.Get("Origin") != scheme+"://"+r.Host {
		apiError(w, 403, "Origin mismatch")
		return false
	}
	return true
}

func manage(w http.ResponseWriter, r *http.Request, b caller, nets []netip.Prefix, gatewayKey string) {
	w.Header().Set("Cache-Control", "no-store")
	if !managementOrigin(w, r, nets) {
		return
	}
	if !isAdmin(r, gatewayKey) {
		apiError(w, 401, "Invalid WebUI login")
		return
	}
	var q change
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil {
		apiError(w, 400, "Invalid request")
		return
	}
	if q.Action == "catalog" || q.Action == "save-catalog" {
		manageCatalog(w, q)
		return
	}
	if q.Action == "cancel-job" {
		if q.Node == "" || q.Node != q.Confirm || !stopJob(q.Node) {
			apiError(w, 409, "This gateway job is no longer active")
		} else {
			jsonResponse(w, 200, map[string]bool{"cancelled": true})
		}
		return
	}
	if q.Action == "clear-history" {
		if q.Node == "" || q.Confirm != q.Node {
			apiError(w, 400, "Confirm the worker history to clear")
		} else if clearHistory(q.Node) != nil {
			apiError(w, 500, "History cleanup incomplete. Check the data volume and retry.")
		} else {
			jsonResponse(w, 200, map[string]bool{"cleared": true})
		}
		return
	}
	if q.Action == "desktop-update" {
		requestDesktopUpdate(w, q)
		return
	}
	if q.Action == "test-capability" {
		requestProbe(w, q)
		return
	}
	if q.Action == "basalt-preset" {
		editBasalt(w, q)
		return
	}
	if q.Action == "basalt" {
		controlBasalt(w, q)
		return
	}
	if q.Action == "power" || q.Action == "save-power" || q.Action == "wake" {
		managePower(w, r, b, q)
		return
	}
	if q.Action == "routing" || q.Action == "save-routing" {
		manageRouting(w, q)
		return
	}
	if q.Action == "unlock" {
		jsonResponse(w, 200, true)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Minute)
	defer cancel()
	if q.Action == "service" || q.Action == "log-level" {
		service(w, b, q, ctx)
		return
	}
	var d struct {
		Nodes []struct {
			IdentityVerification, HostUuid, IPAddress string
			Trusted, Clustered                        bool
		}
	}
	short, end := context.WithTimeout(ctx, 8*time.Second)
	defer end()
	raw, err := b.rpc(short, "discovery:get-nodes", nil)
	if err != nil || json.Unmarshal(raw, &d) != nil {
		apiError(w, 503, "Discovery unavailable")
		return
	}
	pinned, blocked := false, false
	ip, _ := netip.ParseAddr(q.Address)
	invite := netip.MustParsePrefix("192.168.2.0/24").Contains(ip) && ip.As4()[3] > 0 && ip.As4()[3] < 255 && q.Address != "192.168.2.4"
	for _, n := range d.Nodes {
		if q.Node != "" && n.HostUuid == q.Node && n.Trusted && n.IdentityVerification == "pinned" {
			pinned = true
		}
		if n.IPAddress == q.Address && ip.Is4() && ip.IsPrivate() {
			if n.Clustered || n.Trusted || n.IdentityVerification != "unverified" {
				blocked = true
			} else if q.Address != "192.168.2.4" {
				invite = true
			}
		}
	}
	method := ""
	params := map[string]any{}
	if q.Action == "invite" {
		if !invite || blocked {
			apiError(w, 403, "Use an unpaired PC on 192.168.2.0/24 or a discovered private PC")
			return
		}
		method = "cluster:invite-node"
		params["address"] = q.Address
		params["port"] = 14321
	} else if q.Action == "leave" && q.Confirm == "LEAVE" {
		method = "cluster:leave"
	} else if q.Action == "remove" && q.Node != "" && q.Confirm == q.Node {
		raw, err := b.rpc(short, "nodes:get-initial", nil)
		var roster struct {
			Nodes []struct{ NodeUuid, State string }
		}
		if err != nil || json.Unmarshal(raw, &roster) != nil {
			apiError(w, 503, "Roster unavailable")
			return
		}
		for _, peer := range roster.Nodes {
			if peer.NodeUuid == q.Node && peer.State == "member" {
				method = "nodes:remove"
				params["nodeUuid"] = q.Node
			}
		}
		if method == "" {
			apiError(w, 404, "Member not found")
			return
		}
	} else if !pinned {
		apiError(w, 403, "Select an eligible discovered PC or pair it first")
		return
	} else if q.Action == "resume" {
		v := workerPauses()[q.Node]
		var p struct{ Session string }
		if v.State != "paused" || v.Age > 25 || json.Unmarshal(v.Progress, &p) != nil || len(p.Session) != 36 || p.Session != q.Confirm {
			apiError(w, 409, "Pause changed or worker unavailable. Refresh the card and check for worker updates.")
			return
		}
		dir := env("PAIR_STATE_DIR", "/data")
		path := filepath.Join(dir, fmt.Sprintf("resume-%x.json", sha256.Sum256([]byte(q.Node))))
		data, _ := json.Marshal(map[string]any{"Session": p.Session, "Until": time.Now().Unix() + 18})
		f, err := os.CreateTemp(dir, ".resume-*")
		if err == nil {
			defer os.Remove(f.Name())
			_, err = f.Write(data)
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err == nil {
				err = os.Rename(f.Name(), path)
			}
		}
		if err != nil {
			apiError(w, 503, "Could not queue resume")
			return
		}
		jsonResponse(w, 202, true)
		return
	} else if q.Action == "status" {
		method = "engine:remote-get-installed"
		params["node"] = q.Node
	} else {
		switch q.Engine {
		case "ollama", "llamacpp", "lmstudio", "vllm", "strata":
		default:
			apiError(w, 400, "Unsupported engine")
			return
		}
		params["engine"] = q.Engine
		switch q.Action {
		case "get-settings", "preview-settings", "apply-settings":
			method = "engine:" + q.Action
			params["nodeId"] = q.Node
			if q.Action != "get-settings" {
				if q.Settings == nil {
					apiError(w, 400, "Missing settings")
					return
				}
				params["settings"] = q.Settings
				params["expectedRevision"] = q.Revision
				if q.Action == "apply-settings" {
					if len(q.RequestID) < 16 || len(q.RequestID) > 80 {
						apiError(w, 400, "Missing request ID")
						return
					}
					params["requestId"] = q.RequestID
				}
			}
		case "start", "stop", "install", "check-updates", "update", "pull-model", "load-model", "unload-model":
			if q.Engine == "strata" && (q.Action == "install" || q.Action == "update" || q.Action == "check-updates") {
				apiError(w, 400, "Install and update Strata on the desktop")
				return
			}
			method = "engine:remote-" + q.Action
			params["node"] = q.Node
			if strings.HasSuffix(q.Action, "-model") {
				if q.Model == "" || len(q.Model) > 512 || strings.ContainsAny(q.Model, "\r\n\x00") || q.Engine != "ollama" {
					apiError(w, 400, "An Ollama model name is required")
					return
				}
				params["model"] = q.Model
			}
		default:
			apiError(w, 400, "Unsupported action")
			return
		}
	}
	result, err := b.rpc(ctx, method, params)
	if err != nil {
		apiError(w, 502, err.Error())
		return
	}
	jsonResponse(w, 200, result)
}

func isAdmin(r *http.Request, gatewayKey string) bool {
	if r.Context().Value(browserAuthKey{}) == true {
		return true
	}
	raw, err := os.ReadFile(adminPath())
	key := strings.TrimSpace(string(raw))
	return err == nil && len(key) >= 32 && key != gatewayKey && tokenMatches(r, sha256.Sum256([]byte(key)))
}
