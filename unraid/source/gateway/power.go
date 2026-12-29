// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

type wakeRule struct {
	MAC    string
	Models []string
	Auto   bool
}
type wakeRules map[string]wakeRule

var power = struct {
	sync.Mutex
	last map[string]time.Time
}{last: map[string]time.Time{}}

func rules() wakeRules {
	var v wakeRules
	raw, e := os.ReadFile(stateFile("wake"))
	if e != nil || json.Unmarshal(raw, &v) != nil {
		return wakeRules{}
	}
	return v
}
func magic(mac string) ([]byte, error) {
	addr, e := net.ParseMAC(mac)
	if e != nil || len(addr) != 6 || addr[0]&1 != 0 || bytes.Equal(addr, make([]byte, 6)) {
		return nil, errors.New("Enter a unicast Ethernet MAC")
	}
	return append(bytes.Repeat([]byte{255}, 6), bytes.Repeat(addr, 16)...), nil
}
func sendMagic(mac string) error {
	data, e := magic(mac)
	if e != nil {
		return e
	}
	c, e := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4bcast, Port: 9})
	if e != nil {
		return e
	}
	defer c.Close()
	c.SetWriteDeadline(time.Now().Add(time.Second))
	_, e = c.Write(data)
	return e
}
func roster(ctx context.Context, b caller) map[string]bool {
	raw, e := b.rpc(ctx, "nodes:get-initial", nil)
	var members struct {
		Nodes []struct{ NodeUuid, State string }
	}
	if e != nil || json.Unmarshal(raw, &members) != nil {
		return nil
	}
	allowed := map[string]bool{}
	for _, m := range members.Nodes {
		if m.State == "member" && m.NodeUuid != "" {
			allowed[m.NodeUuid] = true
		}
	}
	return allowed
}
func online(d inventory, id string) bool {
	for _, n := range d.Nodes {
		if n.HostUUID == id {
			return true
		}
	}
	return false
}
func wakeOnce(id string, rule wakeRule, send func(string) error) error {
	power.Lock()
	defer power.Unlock()
	if _, blocked := workerPauses()[id]; blocked {
		return errors.New("worker paused")
	}
	if rules()[id].MAC != rule.MAC {
		return errors.New("settings changed")
	}
	if time.Since(power.last[id]) < 3*time.Minute {
		return nil
	}
	if err := send(rule.MAC); err != nil {
		return err
	}
	power.last[id] = time.Now()
	return nil
}
func managePower(w http.ResponseWriter, r *http.Request, b caller, q change) {
	if q.Action == "power" {
		jsonResponse(w, 200, rules())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if !roster(ctx, b)[q.Node] {
		apiError(w, 400, "Select a current cluster member")
		return
	}
	if q.Action == "wake" {
		rule, ok := rules()[q.Node]
		d, known := discover(ctx, b)
		if !ok || !known || online(d, q.Node) || wakeOnce(q.Node, rule, sendMagic) != nil {
			apiError(w, 409, "Check discovery, saved MAC, pause state and LAN")
			return
		}
		jsonResponse(w, 202, true)
		return
	}
	power.Lock()
	defer power.Unlock()
	cfg := rules()
	if q.Address == "" {
		delete(cfg, q.Node)
	} else {
		if _, e := magic(q.Address); e != nil {
			apiError(w, 400, e.Error())
			return
		}
		models := strings.FieldsFunc(q.Model, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' })
		if len(q.Model) > 2048 || q.Auto && len(models) == 0 {
			apiError(w, 400, "Enter the exact model IDs for automatic wake")
			return
		}
		cfg[q.Node] = wakeRule{q.Address, models, q.Auto}
	}
	raw, _ := json.Marshal(cfg)
	if saveJSON("wake", raw) != nil {
		apiError(w, 500, "Could not save power settings")
		return
	}
	jsonResponse(w, 200, cfg)
}

type replayBody struct {
	io.Reader
	io.Closer
}

func peekModel(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	var buf bytes.Buffer
	var req struct{ Model string }
	err := json.NewDecoder(io.TeeReader(io.LimitReader(r.Body, 8<<20), &buf)).Decode(&req)
	r.Body = replayBody{io.MultiReader(&buf, r.Body), r.Body}
	if err != nil {
		return ""
	}
	return req.Model
}
func readyFor(d inventory, model string) bool {
	paused := workerPauses()
	for id, v := range basaltWorkers() {
		if _, skip := paused[id]; !skip && v.State == "ready" && v.Model == model {
			return true
		}
	}
	for _, n := range d.Nodes {
		if n.IdentityVerification != "pinned" && n.IdentityVerification != "local" {
			continue
		}
		if _, blocked := paused[n.HostUUID]; blocked {
			continue
		}
		if slices.Contains(n.ModelsByEngine.Strata, model) || slices.Contains(n.LoadedByEngine.Strata, model) {
			return true
		}
	}
	return false
}
func wakeTarget(cfg wakeRules, order []string, members map[string]bool, d inventory, model string) string {
	if readyFor(d, model) {
		return ""
	}
	paused := workerPauses()
	for id := range cfg {
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	for _, id := range order {
		rule := cfg[id]
		if _, blocked := paused[id]; !blocked && members[id] && rule.Auto && slices.Contains(rule.Models, model) && !online(d, id) {
			return id
		}
	}
	return ""
}
func wakeForRequest(r *http.Request, b caller) bool {
	if b == nil || r.Method != "POST" {
		return true
	}
	cfg := rules()
	var model string
	for _, v := range cfg {
		if v.Auto {
			model = peekModel(r)
			break
		}
	}
	if model == "" {
		return true
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	short, end := context.WithTimeout(ctx, 4*time.Second)
	d, ok := discover(short, b)
	if !ok || readyFor(d, model) {
		end()
		return true
	}
	members := roster(short, b)
	end()
	var policy routeSettings
	raw, _ := os.ReadFile(stateFile("routing"))
	json.Unmarshal(raw, &policy)
	id := wakeTarget(cfg, policy.Order, members, d, model)
	if id == "" {
		return true
	}
	if wakeOnce(id, cfg[id], sendMagic) != nil {
		return false
	}
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
			d, ok = discover(ctx, b)
			if ok && readyFor(d, model) {
				return true
			}
		}
	}
}
