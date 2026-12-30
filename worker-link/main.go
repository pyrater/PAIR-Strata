// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"nvpair-shared/clustertrust"
	"os"
	"time"
)

type ack struct {
	UpdateVersion string            `json:"updateVersion,omitempty"`
	UpdateHold    bool              `json:"updateHold,omitempty"`
	Command       string            `json:"command,omitempty"`
	Resume        bool              `json:"resume,omitempty"`
	States        map[string]string `json:"states,omitempty"`
	Protocol      string            `json:"protocol"`
	Worker        string            `json:"worker"`
	Active        int               `json:"active"`
	Blocked       bool              `json:"blocked"`
}

func syncPause(dir, base, state, why string, report ...string) (ack, error) {
	var out ack
	mesh := clustertrust.Open(dir)
	cfg, ok := mesh.ClientTLSConfigAny()
	if !ok {
		return out, fmt.Errorf("no paired cluster identity")
	}
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{TLSClientConfig: cfg, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	method := "POST"
	if state == "list" {
		method = "GET"
	}
	req, err := http.NewRequest(method, base+"/_icarus/v1/worker-state", nil)
	if err != nil {
		return out, err
	}
	if len(report) > 0 && len(report[0]) <= 512 && json.Valid([]byte(report[0])) {
		req.Header.Set("X-Worker-Progress", report[0])
	}
	if state == "basalt" && len(report) > 0 && len(report[0]) <= 4096 && json.Valid([]byte(report[0])) {
		req.Header.Set("X-Pair-Basalt", report[0])
	}
	req.Header.Set("X-Worker-State", state)
	req.Header.Set("X-Worker-Reason", why)
	resp, err := client.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	out.Active = -1
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&out) != nil || out.Protocol != "icarus-pause-1" || out.Worker != mesh.NodeUUID() || out.Blocked != (state != "ready" && state != "list" && state != "basalt") || out.Active < 0 {
		return out, fmt.Errorf("no valid acknowledgment")
	}
	return out, nil
}

var endpoint = "https://192.168.2.4:17830"

func main() {
	if len(os.Args) != 4 && len(os.Args) != 5 {
		os.Exit(2)
	}
	base := endpoint
	// Keep control independent of the optional native inference listener.
	if os.Getenv("PAIR_NATIVE_CONTROL") == "1" {
		base = "https://192.168.2.4:18081"
	}
	a, e := syncPause(os.Args[1], base, os.Args[2], os.Args[3], os.Args[4:]...)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	json.NewEncoder(os.Stdout).Encode(a)
}
