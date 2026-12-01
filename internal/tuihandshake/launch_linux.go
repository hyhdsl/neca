//go:build linux

// 本文件实现 neca 父进程启动 necat 的 supervisor、握手写入和信号/退出码转发。
package tuihandshake

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// LaunchOptions 描述一次 necat 启动。
type LaunchOptions struct {
	NecatPath string
	Args      []string
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	Env       []string
}

// Launch 启动 necat、写入握手帧、转发信号并返回 necat 退出码。
func Launch(opts LaunchOptions) int {
	if opts.NecatPath == "" {
		fmt.Fprintln(stderrOrDefault(opts.Stderr), "[ERR] necat 路径为空")
		return 2
	}
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		fmt.Fprintf(opts.Stderr, "[ERR] 创建握手管道: %v\n", err)
		return 2
	}
	defer func() {
		_ = readEnd.Close()
		_ = writeEnd.Close()
	}()

	cmd := exec.Command(opts.NecatPath, opts.Args...)
	cmd.Stdin = opts.Stdin
	cmd.Stdout = opts.Stdout
	cmd.Stderr = opts.Stderr
	cmd.ExtraFiles = []*os.File{readEnd}
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	if opts.Env != nil {
		cmd.Env = append(os.Environ(), opts.Env...)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(opts.Stderr, "[ERR] 启动 necat 失败: %v\n", err)
		return 2
	}
	_ = readEnd.Close()

	frame, err := NewFrame()
	if err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		fmt.Fprintf(opts.Stderr, "[ERR] 生成握手帧: %v\n", err)
		return 2
	}
	if err := WriteFrame(writeEnd, frame); err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		fmt.Fprintf(opts.Stderr, "[ERR] 写握手帧: %v\n", err)
		return 2
	}
	_ = writeEnd.Close()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(sigCh)

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	for {
		select {
		case sig := <-sigCh:
			if cmd.Process != nil {
				_ = cmd.Process.Signal(sig)
			}
		case err := <-waitCh:
			return exitCode(err)
		}
	}
}

func stderrOrDefault(w io.Writer) io.Writer {
	if w != nil {
		return w
	}
	return os.Stderr
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return 2
	}
	status, ok := ee.Sys().(syscall.WaitStatus)
	if !ok {
		return 2
	}
	if status.Signaled() {
		return 128 + int(status.Signal())
	}
	return status.ExitStatus()
}
