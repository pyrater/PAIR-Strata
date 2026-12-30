// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"strings"
	"sync"
	"time"

	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

type strataDiscovery struct {
	sync.Mutex
	next time.Time
}

func isStrataHost(name string) bool {
	switch strings.TrimSuffix(strings.ToLower(name), ".exe") {
	case "strata", "strata-app", "strata-app-host":
		return true
	}
	return false
}

// Only probe loopback listeners owned by the GUI. A matching process name
// nominates a port, the manifest's service identity probe authorizes adoption.
func (s *strataDiscovery) find(ctx context.Context, try func(int) int) int {
	s.Lock()
	if time.Now().Before(s.next) {
		s.Unlock()
		return 0
	}
	s.next = time.Now().Add(10 * time.Second)
	s.Unlock()
	pids, err := process.PidsWithContext(ctx)
	if err != nil {
		return 0
	}
	for _, pid := range pids {
		if ctx.Err() != nil {
			return 0
		}
		p := &process.Process{Pid: pid}
		name, err := p.NameWithContext(ctx)
		if err != nil || !isStrataHost(name) {
			continue
		}
		conns, err := gnet.ConnectionsPidWithContext(ctx, "tcp", pid)
		if err != nil {
			continue
		}
		for _, c := range conns {
			if c.Pid == pid && c.Status == "LISTEN" && c.Laddr.IP == "127.0.0.1" && ctx.Err() == nil {
				if got := try(int(c.Laddr.Port)); got != 0 {
					return got
				}
			}
		}
	}
	return 0
}
