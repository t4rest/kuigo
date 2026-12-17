package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLaunch(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "A test.app")
	path := filepath.Join(bundle, "Contents", "MacOS")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUIGO_APP", bundle)
	dir := filepath.Join(t.TempDir(), "working directory")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := os.WriteFile(filepath.Join(path, "kuigo"), []byte("#!/bin/sh\n{ pwd; printf '%s\\n' \"$@\"; } > receipt\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"apply", "-f", "bad"}); err == nil {
		t.Fatal("unexpected write")
	}
	if err := run([]string{"get", "pods", "-l", "app in (api, demo)"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 500; i++ {
		data, err := os.ReadFile("receipt")
		if err == nil && strings.HasSuffix(string(data), "working directory\n--kuigo-launch\nget\npods\n-l\napp in (api, demo)\n") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	data, err := os.ReadFile("receipt")
	t.Fatalf("no valid launch receipt: %q %v", data, err)
}
