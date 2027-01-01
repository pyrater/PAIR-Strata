// SPDX-License-Identifier: Apache-2.0
//
// util holds small cross-platform helpers shared by the worker.
package main

import "os"

// hostname returns the machine's host name, or "unknown" when it cannot be read.
func hostname() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "unknown"
}