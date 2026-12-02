// 本文件实现 neca 无参数时的版本、安装状态与简易命令帮助。
package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/version"
)

const (
	webComposePath = "/opt/ipsec/docker-compose.neca.yml"
	tuiNecatPath   = "/usr/local/libexec/neca/necat"
)

type installState int

const (
	installMissing installState = iota
	installPresent
	installUnknown
)

type bannerCommand struct {
	usage string
	key   string
}

var bannerCommands = []bannerCommand{
	{"neca tui", "banner.cmd.tui"},
	{"neca web --help", "banner.cmd.web"},
	{"neca cert --help", "banner.cmd.cert"},
	{"neca pki --help", "banner.cmd.pki"},
	{"neca help", "banner.cmd.help"},
}

// detectInstallState 只做展示用的存在性检查；真正的启动安全校验仍由 neca tui 负责。
func detectInstallState(path string, executable bool) installState {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return installMissing
		}
		return installUnknown
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return installMissing
	}
	if executable && info.Mode().Perm()&0o111 == 0 {
		return installMissing
	}
	return installPresent
}

func bannerStateLabel(state installState) string {
	switch state {
	case installPresent:
		return i18n.T("banner.installed")
	case installMissing:
		return i18n.T("banner.not_installed")
	default:
		return i18n.T("banner.unknown")
	}
}

func bannerStateName(state installState) string {
	switch state {
	case installPresent:
		return "installed"
	case installMissing:
		return "not_installed"
	default:
		return "unknown"
	}
}

// runBanner 显示版本、Web/TUI 安装状态和常用命令；无参数不再进入交互向导。
func runBanner(env Env) int {
	info := version.Get()
	web := detectInstallState(webComposePath, false)
	tui := detectInstallState(tuiNecatPath, true)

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
			"web":      bannerStateName(web),
			"tui":      bannerStateName(tui),
			"commands": commands,
		})
	}

	fmt.Fprintln(env.Stdout, info.StringFor(progName))
	fmt.Fprintln(env.Stdout)
	fmt.Fprintf(env.Stdout, "  %s: %s\n", i18n.T("banner.web"), bannerStateLabel(web))
	fmt.Fprintf(env.Stdout, "  %s: %s\n", i18n.T("banner.tui"), bannerStateLabel(tui))
	fmt.Fprintln(env.Stdout)
	fmt.Fprintln(env.Stdout, i18n.T("banner.help"))
	for _, cmd := range bannerCommands {
		fmt.Fprintf(env.Stdout, "  %-24s%s\n", cmd.usage, i18n.T(cmd.key))
	}
	return ExitOK
}
