//go:build linux

// 本文件覆盖 necat 安装路径的 root 所有权与符号链接检查。
package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTUIHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runTUI(Env{Args: []string{"--help"}, Stdout: &out, Stderr: &errOut})
	if code != ExitOK || !strings.Contains(out.String(), "neca tui") || !strings.Contains(out.String(), "neca tui update") {
		t.Fatalf("help code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestTUIUpdateHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runTUI(Env{Args: []string{"update", "--help"}, Stdout: &out, Stderr: &errOut})
	if code != ExitOK || !strings.Contains(out.String(), "neca tui update") {
		t.Fatalf("update help code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestTUIRejectsUnknownArgs(t *testing.T) {
	var out, errOut bytes.Buffer
	code := runTUI(Env{Args: []string{"bogus"}, Stdout: &out, Stderr: &errOut})
	if code != ExitUsage {
		t.Fatalf("unknown arg code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestDevNullIsNotTerminal(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if isTerminal(f) {
		t.Fatal("/dev/null must not be treated as a TTY")
	}
}

func TestSecureNecat(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("需要 root 才能验证 root-owned 路径")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "necat")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := secureNecat(path); err != nil {
		t.Fatalf("secureNecat valid path: %v", err)
	}
	link := filepath.Join(dir, "necat-link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := secureNecat(link); err == nil {
		t.Fatal("symlink must be rejected")
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := secureNecat(path); err == nil {
		t.Fatal("non-executable file must be rejected")
	}
}
