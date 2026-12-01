//go:build linux

// 本文件实现 neca tui 官方启动器：root/TTY 检查、necat 路径检查和握手启动。
package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/hyhdsl/neca/internal/tuihandshake"
)

var necatPath = "/usr/local/libexec/neca/necat"

func newTUICommand() Command {
	return Command{
		Name:    "tui",
		Summary: "启动宿主机 root TUI（necat）",
		Group:   "meta",
		Surface: SurfaceBackend,
		Run:     runTUI,
	}
}

func runTUI(env Env) int {
	if len(env.Args) == 1 && (env.Args[0] == "--help" || env.Args[0] == "-h") {
		fmt.Fprintln(env.Stdout, "用法: sudo neca tui")
		fmt.Fprintln(env.Stdout, "启动宿主机 root TUI；需要已安装 /usr/local/libexec/neca/necat。")
		return ExitOK
	}
	if len(env.Args) > 0 {
		fmt.Fprintln(env.Stderr, "[ERR] neca tui 不接受参数")
		return ExitUsage
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(env.Stderr, "[ERR] neca tui 需要 root 权限运行")
		return ExitPrecondition
	}
	if !isTerminal(env.Stdin) || !isTerminal(env.Stdout) {
		fmt.Fprintln(env.Stderr, "[ERR] neca tui 需要交互式终端")
		return ExitPrecondition
	}
	if err := secureNecat(necatPath); err != nil {
		fmt.Fprintln(env.Stderr, "[ERR] necat 安装路径未找到或不安全；请重新安装宿主机 TUI 组件")
		return ExitPrecondition
	}
	return tuihandshake.Launch(tuihandshake.LaunchOptions{
		NecatPath: necatPath,
		Stdin:     env.Stdin,
		Stdout:    env.Stdout,
		Stderr:    env.Stderr,
	})
}

func secureNecat(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("necat 路径不是规范绝对路径")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return fmt.Errorf("necat 不是安全的可执行普通文件")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != 0 {
		return fmt.Errorf("necat 不属于 root")
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return err
	}
	dirSt, ok := dirInfo.Sys().(*syscall.Stat_t)
	if !ok || dirSt.Uid != 0 {
		return fmt.Errorf("necat 目录不属于 root")
	}
	if dirInfo.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("necat 目录可被 group/other 写入")
	}
	return nil
}

func isTerminal(v any) bool {
	f, ok := v.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
