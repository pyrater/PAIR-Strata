// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

type clientName struct {
	name  string
	until time.Time
}

var clients = struct {
	sync.Mutex
	jobs   map[string]string
	recent []string
	names  map[string]clientName
	slots  chan struct{}
}{jobs: map[string]string{}, names: map[string]clientName{}, slots: make(chan struct{}, 8)}

// Use only the direct TCP peer. Reverse lookup never blocks inference or
// dashboard rendering. No incoming forwarding headers are trusted.
func noteRequester(id, remote string) {
	addr, err := netip.ParseAddrPort(remote)
	if err != nil {
		return
	}
	ip := addr.Addr().Unmap().String()
	clients.Lock()
	defer clients.Unlock()
	clients.jobs[id] = ip
	if time.Now().Before(clients.names[ip].until) {
		return
	}
	select {
	case clients.slots <- struct{}{}:
	default:
		return
	}
	if len(clients.names) >= 512 {
		for k := range clients.names {
			delete(clients.names, k)
			break
		}
	}
	clients.names[ip] = clientName{"", time.Now().Add(time.Minute)}
	go func() {
		defer func() { <-clients.slots }()
		ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
		defer cancel()
		names, err := net.DefaultResolver.LookupAddr(ctx, ip)
		if err != nil || len(names) == 0 {
			return
		}
		name := strings.TrimSuffix(names[0], ".")
		if name == "" || len(name) > 253 || strings.ContainsAny(name, " \t\r\n\\") {
			return
		}
		clients.Lock()
		defer clients.Unlock()
		if _, ok := clients.names[ip]; ok {
			clients.names[ip] = clientName{name, time.Now().Add(10 * time.Minute)}
		}
	}()
}

func finishRequester(id string) {
	clients.Lock()
	defer clients.Unlock()
	clients.recent = append(clients.recent, id)
	if len(clients.recent) > 300 {
		delete(clients.jobs, clients.recent[0])
		clients.recent = clients.recent[1:]
	}
}

func annotateRequesters(jobs []row) {
	clients.Lock()
	defer clients.Unlock()
	for _, j := range jobs {
		var id string
		json.Unmarshal(j["id"], &id)
		if ip := clients.jobs[id]; ip != "" {
			j["requestIP"], _ = json.Marshal(ip)
			if v := clients.names[ip]; v.name != "" && time.Now().Before(v.until) {
				j["requestHost"], _ = json.Marshal(v.name)
			}
		}
	}
}
