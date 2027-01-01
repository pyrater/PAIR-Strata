//go:build !windows

// SPDX-License-Identifier: Apache-2.0
package main

import "errors"

func trackChildren() (func() error, error) { return func() error { return nil }, nil }

func basaltListener() (int, error) { return 0, errors.New("requires Windows TCP table") }
