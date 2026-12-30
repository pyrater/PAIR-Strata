// SPDX-License-Identifier: Apache-2.0
package main

import "testing"

func TestStrataHost(t *testing.T) {
	for name, expected := range map[string]bool{"Strata.exe": true, "strata-app-host": true, "python.exe": false, "other-strata": false, "strata-helper": false} {
		if isStrataHost(name) != expected {
			t.Fatal(name)
		}
	}
}
