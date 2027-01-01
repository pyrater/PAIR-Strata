// SPDX-License-Identifier: Apache-2.0
//
// netprobe provides the reachability probe used before the worker starts serving.
package main

import (
	"net"
	"time"
)

// probeDial dials addr with a timeout. Success means the network stack is up.
func probeDial(addr string, timeout time.Duration) (bool, error) {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false, nil
	}
	_ = conn.Close()
	return true, nil
}