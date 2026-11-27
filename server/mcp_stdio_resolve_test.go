package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNodeVerOrdering(t *testing.T) {
	// v24 must sort newer than v9 and v20 (numeric, not string, compare).
	if !nodeVerLess("v9.5.0", "v24.18.0") {
		t.Fatal("v9.5.0 should be < v24.18.0")
	}
	if !nodeVerLess("v20.11.1", "v24.0.0") {
		t.Fatal("v20.11.1 should be < v24.0.0")
	}
	// Minor compared numerically: 18 > 9, so v24.18.0 is NOT less than v24.9.0.
	if nodeVerLess("v24.18.0", "v24.9.0") {
		t.Fatal("v24.18.0 (minor 18) should not be < v24.9.0 (minor 9)")
	}
}

func TestNewestNvmBinDescending(t *testing.T) {
	root := t.TempDir()
	for _, v := range []string{"v9.5.0", "v24.18.0", "v20.11.1"} {
		if err := os.MkdirAll(filepath.Join(root, v, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := newestNvmBin(root)
	if len(got) != 3 || filepath.Base(filepath.Dir(got[0])) != "v24.18.0" {
		t.Fatalf("expected v24.18.0 bin first, got %v", got)
	}
}

func TestResolveStdioCommandAbsolutePassthrough(t *testing.T) {
	abs := "/usr/local/bin/npx"
	cmd, env := resolveStdioCommand(abs, nil)
	if cmd != abs || env != nil {
		t.Fatalf("absolute command must pass through unchanged, got cmd=%q env=%v", cmd, env)
	}
}

func TestResolveStdioCommandFoundInNodeDir(t *testing.T) {
	// A bare command not on PATH but present in a candidate dir should resolve to
	// the absolute path and inject that dir into the child's PATH.
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-npx-xyz")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NVM_BIN", dir) // nodeBinDirs picks this up first

	cmd, env := resolveStdioCommand("fake-npx-xyz", map[string]string{"FOO": "bar"})
	if cmd != bin {
		t.Fatalf("expected resolved path %q, got %q", bin, cmd)
	}
	if env["FOO"] != "bar" {
		t.Fatalf("existing env must be preserved, got %v", env)
	}
	if !pathListContains(env["PATH"], dir) {
		t.Fatalf("resolved bin dir must be prepended to PATH, got %q", env["PATH"])
	}
}
