//go:build linux

// 本文件是 necat TUI 的独立二进制入口；只负责启动来源校验和 TUI 主循环。
package main

import (
	"fmt"
	"os"

	"github.com/hyhdsl/neca/internal/core"
	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/tui"
	"github.com/hyhdsl/neca/internal/tuihandshake"
	"github.com/hyhdsl/neca/internal/version"
	"golang.org/x/term"
)

func main() {
	updateMode := false
	args := os.Args[1:]
	for _, arg := range args {
		switch arg {
		case "--update":
			updateMode = true
		case "--version":
			fmt.Println(version.Get().StringFor("necat"))
			return
		case "--protocol-version":
			fmt.Printf("%d\n", tuihandshake.ProtocolVersion)
			return
		case "--help", "-h":
			fmt.Println("necat TUI（由 neca tui 启动）")
			fmt.Println("  neca tui        打开首页")
			fmt.Println("  neca tui update 打开升级页")
			return
		default:
			fmt.Fprintln(os.Stderr, "[ERR] 未知参数；请使用 neca tui")
			os.Exit(1)
		}
	}
	configLang, _ := core.ReadConfigLanguage(core.ConfigFilePath())
	lang, err := i18n.ResolveWithConfig("", configLang)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ERR] 语言无效: %v\n", err)
		os.Exit(1)
	}
	if err := i18n.SetLanguage(lang); err != nil {
		fmt.Fprintf(os.Stderr, "[ERR] 语言无效: %v\n", err)
		os.Exit(1)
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
	var runErr error
	if updateMode {
		runErr = tui.RunForUpdate(service)
	} else {
		runErr = tui.Run(service)
	}
	if runErr != nil {
		fmt.Fprintf(os.Stderr, "[ERR] TUI 运行失败: %v\n", runErr)
		os.Exit(2)
	}
}

func isTTY(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}
