//go:build linux

// 本文件实现 necat 子进程的启动来源校验：父进程与受控握手 FD。
package tuihandshake

import (
	"fmt"
	"os"
)

// DefaultLauncherPath 是生产环境 neca 的固定安装路径。
const DefaultLauncherPath = "/usr/local/bin/neca"

// ChildOptions 控制 necat 启动校验；测试可覆盖期望父进程。
type ChildOptions struct {
	FD                   int
	ExpectedLauncherPath string
	ExpectedPPID         int
}

// VerifyChild 校验父进程 executable 和握手帧；必须在进入 TUI 前调用。
func VerifyChild(opts ChildOptions) (Frame, error) {
	if opts.FD == 0 {
		opts.FD = 3
	}
	if opts.ExpectedLauncherPath == "" {
		opts.ExpectedLauncherPath = DefaultLauncherPath
	}
	if opts.ExpectedPPID == 0 {
		opts.ExpectedPPID = os.Getppid()
	}
	if opts.ExpectedPPID <= 1 {
		return Frame{}, fmt.Errorf("握手父进程无效: ppid=%d", opts.ExpectedPPID)
	}
	f := os.NewFile(uintptr(opts.FD), "neca-handshake")
	if f == nil {
		return Frame{}, fmt.Errorf("握手 FD %d 不存在", opts.FD)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Frame{}, fmt.Errorf("检查握手 FD: %w", err)
	}
	if info.Mode()&os.ModeNamedPipe == 0 {
		return Frame{}, fmt.Errorf("握手 FD 类型错误: %s", info.Mode())
	}
	if err := sameFile(opts.ExpectedLauncherPath, fmt.Sprintf("/proc/%d/exe", opts.ExpectedPPID)); err != nil {
		return Frame{}, fmt.Errorf("父进程不是已安装的 neca: %w", err)
	}
	frame, err := ReadFrame(f)
	if err != nil {
		return Frame{}, err
	}
	return frame, nil
}

func sameFile(a, b string) error {
	ai, err := os.Stat(a)
	if err != nil {
		return err
	}
	bi, err := os.Stat(b)
	if err != nil {
		return err
	}
	if !os.SameFile(ai, bi) {
		return fmt.Errorf("文件身份不一致")
	}
	return nil
}
