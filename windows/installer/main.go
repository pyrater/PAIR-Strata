// SPDX-License-Identifier: Apache-2.0
package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func unpack(file, dir, digest string) error {
	f, e := os.Open(file)
	if e != nil {
		return e
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, f)
	if e != nil {
		return e
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != digest {
		return fmt.Errorf("SHA-256 mismatch")
	}
	zr, e := zip.NewReader(f, n)
	if e != nil {
		return e
	}
	left := int64(1500 << 20)
	for _, entry := range zr.File {
		if entry.Name == "PAIR-Strata/" {
			continue
		}
		rel, ok := strings.CutPrefix(entry.Name, "PAIR-Strata/")
		name := filepath.FromSlash(rel)
		if !ok || !filepath.IsLocal(name) || strings.ContainsAny(rel, "\\:") || strings.Contains(rel, "..") || rel == "" {
			return fmt.Errorf("invalid path")
		}
		dest := filepath.Join(dir, name)
		if entry.FileInfo().IsDir() {
			if e = os.MkdirAll(dest, 0755); e != nil {
				return e
			}
			continue
		}
		if !entry.Mode().IsRegular() || entry.UncompressedSize64 > uint64(left) {
			return fmt.Errorf("invalid entry")
		}
		if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
			return e
		}
		src, e := entry.Open()
		if e != nil {
			return e
		}
		dst, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if e != nil {
			src.Close()
			return e
		}
		size, e := io.Copy(dst, io.LimitReader(src, left+1))
		ce := dst.Close()
		src.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		left -= size
		if left < 0 {
			return fmt.Errorf("archive too large")
		}
	}
	for _, part := range []string{"PAIR.exe", "resources/app.asar", "resources/basalt.cjs", "resources/pair-gpu-sample.exe", "resources/pair-worker-link.exe", "resources/cli-bin/nvpair-ui-broker.exe", "resources/pair-install.exe", "resources/pair-prelogin.exe", "resources/pair-display.exe"} {
		info, e := os.Stat(filepath.Join(dir, part))
		if e != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("missing %s", part)
		}
	}
	return nil
}
func main() {
	if len(os.Args) != 5 {
		os.Exit(2)
	}
	dir, file, digest, pid := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	if !filepath.IsAbs(dir) || filepath.Dir(dir) == dir {
		os.Exit(2)
	}
	if _, e := os.Stat(filepath.Join(dir, "resources", "pair-install.exe")); e != nil {
		os.Exit(2)
	}
	log, _ := os.Create(file + ".log")
	run := func() error { cmd := exec.Command(filepath.Join(dir, "PAIR.exe")); cmd.Dir = dir; return cmd.Start() }
	if !wait(pid) {
		fmt.Fprintln(log, "Could not confirm exit")
		return
	}
	update := func() error {
		stage, e := os.MkdirTemp(filepath.Dir(dir), ".pair-update-")
		if e != nil {
			return e
		}
		if e = unpack(file, stage, digest); e != nil {
			os.RemoveAll(stage)
			return e
		}
		old := stage + "-backup"
		for i := 0; i < 20; i++ {
			e = os.Rename(dir, old)
			if e == nil {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		if e != nil {
			os.RemoveAll(stage)
			return e
		}
		fmt.Fprintln(log, "Backup", old)
		if e = os.Rename(stage, dir); e == nil {
			if e = run(); e == nil {
				os.Remove(file)
				return nil
			}
			if err := os.Rename(dir, stage); err != nil {
				return err
			}
		}
		if err := os.Rename(old, dir); err != nil {
			return err
		}
		return e
	}
	if e := update(); e != nil {
		fmt.Fprintln(log, e)
		run()
	} else {
		fmt.Fprintln(log, "Installed")
	}
}
