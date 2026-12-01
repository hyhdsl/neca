//go:build linux

// 本文件覆盖 neca -> necat 的握手启动路径。
package tuihandshake

import (
	"bytes"
	"os"
	"strconv"
	"syscall"
	"testing"
)

func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_NECA_HANDSHAKE_HELPER") != "1" {
		return
	}
	_, err := VerifyChild(ChildOptions{
		ExpectedLauncherPath: os.Args[0],
		ExpectedPPID:         os.Getppid(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("GO_NECA_SELF_SIGNAL") == "1" {
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}
	if code := os.Getenv("GO_NECA_HELPER_EXIT"); code != "" {
		if n, err := strconv.Atoi(code); err == nil {
			os.Exit(n)
		}
	}
	os.Exit(0)
}

func TestLaunchExitCode(t *testing.T) {
	opts := LaunchOptions{
		NecatPath: os.Args[0],
		Args:      []string{"-test.run=TestHelperProcess"},
		Env:       []string{"GO_WANT_NECA_HANDSHAKE_HELPER=1", "GO_NECA_HELPER_EXIT=7"},
	}
	var stderr bytes.Buffer
	opts.Stderr = &stderr
	if code := Launch(opts); code != 7 {
		t.Fatalf("Launch exit = %d, want 7; stderr=%s", code, stderr.String())
	}
}

func TestLaunchSignalExitCode(t *testing.T) {
	opts := LaunchOptions{
		NecatPath: os.Args[0],
		Args:      []string{"-test.run=TestHelperProcess"},
		Env:       []string{"GO_WANT_NECA_HANDSHAKE_HELPER=1", "GO_NECA_SELF_SIGNAL=1"},
	}
	var stderr bytes.Buffer
	opts.Stderr = &stderr
	if code := Launch(opts); code != 143 {
		t.Fatalf("Launch signal exit = %d, want 143; stderr=%s", code, stderr.String())
	}
}

func TestVerifyChildRejectsMissingFD(t *testing.T) {
	if _, err := VerifyChild(ChildOptions{FD: 999, ExpectedLauncherPath: os.Args[0], ExpectedPPID: os.Getppid()}); err == nil {
		t.Fatal("missing handshake FD must be rejected")
	}
}

func TestLaunchHandshake(t *testing.T) {
	opts := LaunchOptions{
		NecatPath: os.Args[0],
		Args:      []string{"-test.run=TestHelperProcess"},
		Env:       []string{"GO_WANT_NECA_HANDSHAKE_HELPER=1"},
	}
	var stdout, stderr bytes.Buffer
	opts.Stdout = &stdout
	opts.Stderr = &stderr
	code := Launch(opts)
	if code != 0 {
		t.Fatalf("Launch exit %d; stderr=%s", code, stderr.String())
	}
}
