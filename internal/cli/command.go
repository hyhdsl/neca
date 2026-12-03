// 本文件实现 CLI 命令结构、参数解析与执行入口。
package cli

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/core"
	"github.com/hyhdsl/neca/internal/i18n"
)

// Env 是执行一次子命令所需的运行时环境。
//
// 命令实现不得直接读写 os.Stdout / os.Args：I/O 全部从 Env 取，
// 这样单元测试、未来的 --json 模式以及 Web 端复用都不必修改命令本身。
type Env struct {
	Origin    Origin // 命令来源：cli/web/helper；默认 cli
	RequestID string // 审计关联 ID；空值由 core 生成
	Actor     string // v2 操作者；空值回退到操作系统用户
	Target    string // v2 操作对象（资产/租户）；空值回退到证书 CN

	Stdin  io.Reader // 交互命令输入
	Stdout io.Writer // 正常输出
	Stderr io.Writer // 错误与告警
	Args   []string  // 子命令之后的参数（不含子命令名）

	JSON    bool   // --json 结构化输出
	DryRun  bool   // --dry-run 只打印动作
	Yes     bool   // --yes/-y：显式跳过 Y/N 确认
	Quiet   bool   // -q/--quiet 仅输出错误
	Lang    string // 已解析语言
	Action  string // 命令名，用于 JSON 信封/审计
	CN      string // 第一个位置参数，用于 JSON 信封
	Started time.Time
}

// Command 是一个可注册的 CLI 子命令。
//
// 新增子命令时只实现 Run 并注册，不需要修改 Run 函数里的分发 switch，
// 也不需要手写帮助文本——帮助由注册表自动生成。
type Surface string

const (
	SurfaceBackend Surface = "backend"
	SurfaceWeb     Surface = "web"
	SurfaceShared  Surface = "shared"
)

// Origin 是命令执行来源，供审计与策略使用。
type Origin string

const (
	OriginCLI    Origin = "cli"
	OriginWeb    Origin = "web"
	OriginHelper Origin = "helper"
)

// ConfirmationMode 声明命令是否需要交互式确认。
type ConfirmationMode string

const (
	ConfirmationNone ConfirmationMode = "none"
	ConfirmationYN   ConfirmationMode = "yn-default-no"
)

// Command 是一个可注册的 CLI 子命令。
//
// 新增子命令时只实现 Run 并注册；M9.2 增加的元数据先用于策略/审计，
// 不改变现有命令行为。
type Command struct {
	Name         string           // 子命令名，例如 "list"
	Interactive  bool             // 交互命令必须直接使用真实 TTY，不能走输出缓冲
	Aliases      []string         // 兼容别名；不得与任何命令名/别名冲突
	Summary      string           // 帮助列表里的一句话说明（默认语言）
	SummaryKey   string           // 可选 i18n key；内置命令由注册表设置
	Group        string           // 功能分组，例如 cert/pki/web/trash
	Surface      Surface          // backend/web/shared；空值按 backend
	Write        bool             // 是否修改持久状态（PKI/config/trash）
	Confirmation ConfirmationMode // none / yn-default-no；空值按 none
	AuditEvent   string           // 审计事件名；空值表示沿用命令名
	Deprecated   bool             // 是否已废弃
	Run          func(Env) int    // 返回进程退出码（见 ExitOK 等常量）
}

// Registry 保存子命令表，是 CLI 的扩展点。
//
// 并发不安全：只在启动阶段构建，构建完成后只读。若未来需要插件式动态注册，
// 应在进程启动时一次性注册完毕，而不是运行期增删。
type Registry struct {
	byName map[string]*Command
	order  []*Command
}

// NewRegistry 创建一个空注册表。
func NewRegistry() *Registry {
	return &Registry{byName: make(map[string]*Command)}
}

// Register 注册一个子命令。
//
// 返回错误而不是 panic，便于未来集中注册多个命令时一次性报告冲突；
// 内置命令使用 MustRegister，让编程错误在测试阶段立即暴露。
func (r *Registry) Register(cmd Command) error {
	if cmd.Name == "" {
		return errors.New("cli: command name must not be empty")
	}
	if strings.ContainsAny(cmd.Name, " \t\r\n") {
		return fmt.Errorf("cli: command name %q must not contain whitespace", cmd.Name)
	}
	if cmd.Run == nil {
		return fmt.Errorf("cli: command %q has nil Run", cmd.Name)
	}
	if _, exists := r.byName[cmd.Name]; exists {
		return fmt.Errorf("cli: command %q already registered", cmd.Name)
	}
	for _, alias := range cmd.Aliases {
		if alias == "" {
			return fmt.Errorf("cli: command %q has empty alias", cmd.Name)
		}
		if _, exists := r.byName[alias]; exists {
			return fmt.Errorf("cli: alias %q of command %q already registered", alias, cmd.Name)
		}
	}

	normalized, err := normalizeCommand(cmd)
	if err != nil {
		return err
	}
	copied := normalized
	r.byName[copied.Name] = &copied
	for _, alias := range copied.Aliases {
		r.byName[alias] = &copied
	}
	r.order = append(r.order, &copied)
	return nil
}

// backendCommand 为内置命令填充 v0.5 命令元数据；不改变执行行为。
func backendCommand(cmd Command, group string, write bool) Command {
	cmd.Group = group
	cmd.Surface = SurfaceBackend
	cmd.Write = write
	if cmd.AuditEvent == "" {
		cmd.AuditEvent = cmd.Name
	}
	return cmd
}

func normalizeCommand(cmd Command) (Command, error) {
	if cmd.Surface == "" {
		cmd.Surface = SurfaceBackend
	}
	switch cmd.Surface {
	case SurfaceBackend, SurfaceWeb, SurfaceShared:
	default:
		return Command{}, fmt.Errorf("cli: command %q has invalid surface %q", cmd.Name, cmd.Surface)
	}

	if cmd.Confirmation == "" {
		cmd.Confirmation = ConfirmationNone
	}
	switch cmd.Confirmation {
	case ConfirmationNone, ConfirmationYN:
	default:
		return Command{}, fmt.Errorf("cli: command %q has invalid confirmation %q", cmd.Name, cmd.Confirmation)
	}
	if cmd.Confirmation == ConfirmationYN && !cmd.Write {
		return Command{}, fmt.Errorf("cli: command %q requests confirmation for a read-only command", cmd.Name)
	}
	return cmd, nil
}

// MustRegister 注册命令，冲突时 panic；仅用于内置命令这类静态注册。
func (r *Registry) MustRegister(cmd Command) {
	if err := r.Register(cmd); err != nil {
		panic(err)
	}
}

// Lookup 按名称或别名查找命令。
func (r *Registry) Lookup(name string) (*Command, bool) {
	cmd, ok := r.byName[name]
	return cmd, ok
}

// Commands 返回按名称排序的命令列表（每个命令只出现一次，不含别名）。
// 返回值是副本，调用方修改不会影响注册表。
func (r *Registry) Commands() []*Command {
	cmds := append([]*Command(nil), r.order...)
	sort.Slice(cmds, func(i, j int) bool { return cmds[i].Name < cmds[j].Name })
	return cmds
}

// WriteHelp 输出帮助文本。
//
// 命令列表由注册表生成：新增命令只需注册，帮助自动包含；
// 全局开关（--version / -V）不属于子命令，单独列在"通用开关"里。
// printUsage writes a localized usage block and exits successfully.
func printUsage(env Env, key string) int {
	fmt.Fprintln(env.Stdout, i18n.T(key))
	return ExitOK
}

func (r *Registry) WriteHelp(w io.Writer) {
	fmt.Fprintf(w, "%s\n\n", i18n.T("app.title"))
	fmt.Fprintln(w, i18n.T("app.usage"))
	fmt.Fprintln(w, i18n.T("app.usage_line"))
	fmt.Fprintln(w)
	fmt.Fprintln(w, i18n.T("app.commands"))
	for _, cmd := range r.Commands() {
		name := cmd.Name
		if len(cmd.Aliases) > 0 {
			name += i18n.T("app.alias", strings.Join(cmd.Aliases, ", "))
		}
		// 按显示宽度补齐（中文别名占 2 列），不能用 %-28s 的字节宽度。
		padding := 28 - core.DisplayWidth(name)
		if padding < 0 {
			padding = 0
		}
		summary := cmd.Summary
		if cmd.SummaryKey != "" && i18n.Has(cmd.SummaryKey) {
			summary = i18n.T(cmd.SummaryKey)
		}
		fmt.Fprintf(w, "  %s%s %s\n", name, strings.Repeat(" ", padding), summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, i18n.T("app.global"))
	fmt.Fprintln(w, i18n.T("app.global.version"))
	fmt.Fprintln(w, i18n.T("app.global.json"))
	fmt.Fprintln(w, i18n.T("app.global.dry_run"))
	fmt.Fprintln(w, i18n.T("app.global.yes"))
	fmt.Fprintln(w, i18n.T("app.global.lang"))
	fmt.Fprintln(w, i18n.T("app.global.config"))
	fmt.Fprintln(w, i18n.T("app.global.quiet"))
	fmt.Fprintln(w)
	fmt.Fprintln(w, i18n.T("app.footer"))
}
