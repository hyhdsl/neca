// 本文件实现 neca 无参数时的版本与常用命令帮助。
package cli

import (
	"fmt"

	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/version"
)

type bannerCommand struct {
	usage string
	key   string
}

var bannerCommands = []bannerCommand{
	{"neca cert --help", "banner.cmd.cert"},
	{"neca pki --help", "banner.cmd.pki"},
	{"neca help", "banner.cmd.help"},
}

// runBanner 显示版本与常用命令。
func runBanner(env Env) int {
	info := version.Get()
	if env.JSON {
		commands := make([]string, 0, len(bannerCommands))
		for _, cmd := range bannerCommands {
			commands = append(commands, cmd.usage)
		}
		return emitJSON(env, "banner", "", nil, map[string]any{
			"version":  info.Version,
			"commit":   info.Commit,
			"date":     info.Date,
			"go":       info.GoVersion,
			"goos":     info.OS,
			"goarch":   info.Arch,
			"commands": commands,
		})
	}
	fmt.Fprintln(env.Stdout, info.StringFor(progName))
	fmt.Fprintln(env.Stdout)
	fmt.Fprintln(env.Stdout, i18n.T("banner.help"))
	for _, cmd := range bannerCommands {
		fmt.Fprintf(env.Stdout, "  %-24s%s\n", cmd.usage, i18n.T(cmd.key))
	}
	return ExitOK
}
