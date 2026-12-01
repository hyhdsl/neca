//go:build linux

// 本文件是 necat TUI 的独立二进制入口；只负责启动来源校验和 TUI 主循环。
package main

import (
	"fmt"
	"os"

	"github.com/hyhdsl/neca/internal/tui"
	"github.com/hyhdsl/neca/internal/tuihandshake"
	"github.com/hyhdsl/neca/internal/version"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version":
			fmt.Println(version.Get().StringFor("necat"))
			return
		case "--protocol-version":
			fmt.Printf("%d\n", tuihandshake.ProtocolVersion)
			return
		case "--help", "-h":
			fmt.Println("necat TUI（由 neca tui 启动）")
			return
		default:
			fmt.Fprintln(os.Stderr, "[ERR] 未知参数；请使用 neca tui")
			os.Exit(1)
		}
	}
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "[ERR] necat 需要 root 权限运行")
		os.Exit(3)
	}
	if !isTTY(os.Stdin) || !isTTY(os.Stdout) {
		fmt.Fprintln(os.Stderr, "[ERR] necat 需要交互式终端")
		os.Exit(3)
	}
	if _, err := tuihandshake.VerifyChild(tuihandshake.ChildOptions{}); err != nil {
		fmt.Fprintf(os.Stderr, "[ERR] necat 启动来源校验失败: %v\n", err)
		os.Exit(3)
	}
	service, err := tui.NewService()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ERR] TUI 初始化失败: %v\n", err)
		os.Exit(2)
	}
	if err := tui.Run(service); err != nil {
		fmt.Fprintf(os.Stderr, "[ERR] TUI 运行失败: %v\n", err)
		os.Exit(2)
	}
}

func isTTY(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
