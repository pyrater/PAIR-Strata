// SPDX-License-Identifier: Apache-2.0
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func checkLayout() error {
	state := env("PAIR_STATE_DIR", "/data")
	ui := env("PAIR_UI_DIR", "/webui")
	for _, name := range []string{"index.html", "app.js", "style.css"} {
		p := filepath.Join(ui, name)
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 4<<20 {
			return fmt.Errorf("invalid UI file %s", name)
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		f.Close()
	}
	for _, name := range []string{"api-key", "admin-key"} {
		path := filepath.Join(state, name)
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("invalid key path %s", path)
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		f.Close()
	}
	f, err := os.CreateTemp(state, ".layout-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}
