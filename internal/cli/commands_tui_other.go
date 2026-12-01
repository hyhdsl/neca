//go:build !linux

// 本文件在非 Linux 平台提供 tui 命令的明确拒绝，避免跨平台构建缺符号。
package cli

import "fmt"

func newTUICommand() Command {
	return Command{
		Name:    "tui",
		Summary: "启动宿主机 root TUI（necat；仅 Linux）",
		Group:   "meta",
		Surface: SurfaceBackend,
		Run: func(env Env) int {
			fmt.Fprintln(env.Stderr, "[ERR] neca tui 仅支持 Linux 宿主机")
			return ExitPrecondition
		},
	}
}
