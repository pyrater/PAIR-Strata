package main

import (
	"os"
	"testing"
)

func TestPackage(t *testing.T) {
	file := os.Getenv("TEST_ZIP")
	if file == "" {
		t.Skip()
	}
	if unpack(file, t.TempDir(), "invalid") == nil {
		t.Fatal("bad digest accepted")
	}
	if err := unpack(file, t.TempDir(), os.Getenv("TEST_SHA")); err != nil {
		t.Fatal(err)
	}
}
