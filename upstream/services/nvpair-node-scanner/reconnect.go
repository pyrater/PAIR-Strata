// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"time"

	"nvpair-shared/noderec"
)

// The roster supplies an address hint only. Require the current peer pin and
// its authenticated node-info service inventory before publishing anything.
type memberHint struct {
	NodeUUID, IPAddress, State string
}

func (m memberHint) eligible(self string) bool {
	return m.State == "member" && m.NodeUUID != "" && m.NodeUUID != self && net.ParseIP(m.IPAddress).IsPrivate()
}

func (d *daemon) reconnectMembers(ctx context.Context) {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		data, err := os.ReadFile(filepath.Join(d.clusterDir, "members.json"))
		var roster []memberHint
		if err == nil && json.Unmarshal(data, &roster) == nil {
			for _, m := range roster {
				if ctx.Err() != nil {
					return
				}
				if !m.eligible(d.reg.record().HostUUID) || !d.mesh.HasPin(m.NodeUUID) || d.peerEvidenceFresh(m.NodeUUID) {
					continue
				}
				target := noderec.DirectoryNode{HostUUID: m.NodeUUID, ClusterUUID: m.NodeUUID, IP: m.IPAddress,
					IPs: []string{m.IPAddress}, DiscoveryRecordID: "roster:" + m.NodeUUID,
					Services: map[noderec.ServiceKey]noderec.ServiceStatus{noderec.ServiceNodeInfo: {Port: noderec.SRVPort}}}
				probe, cancel := context.WithTimeout(ctx, 3*time.Second)
				sample, ok := d.readPeerInfo(probe, target)
				cancel()
				if !ok {
					continue
				}
				d.peerMu.Lock()
				if ctx.Err() == nil && d.currentPin(sample) && !d.peerEvidenceFresh(m.NodeUUID) {
					d.publishPeerInfo(target.DiscoveryRecordID, sample)
				}
				d.peerMu.Unlock()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
