// 本文件实现 M1 阶段的证书生命周期命令。
package cli

import (
	"context"
	"fmt"

	"github.com/hyhdsl/neca/internal/core"
)

// coreDeps 是 M1 只读命令需要的 core 组件。
//
// 每次命令执行都重新加载配置（创建目录骨架、校验 CA），
// 与旧脚本 init_env() 的时机一致。
type coreDeps struct {
	cfg    *core.Config
	store  *core.FileIndexStore
	oss    *core.OpenSSL
	engine *core.Engine
}

// newCoreDeps 构造 core 依赖。
func newCoreDeps() (*coreDeps, error) {
	cfg, err := core.LoadConfig()
	if err != nil {
		return nil, err
	}
	runner := core.NewExecRunner()
	return &coreDeps{
		cfg:    cfg,
		store:  core.NewFileIndexStore(cfg.IndexFile, cfg.LockFile),
		oss:    core.NewOpenSSL(runner),
		engine: core.NewEngine(cfg, runner),
	}, nil
}

// exitForError 把 core 错误类别映射成文档 §6.3 的退出码。
func exitForError(err error) int {
	switch core.KindOf(err) {
	case core.KindUsage:
		return ExitUsage
	case core.KindPrecondition:
		return ExitPrecondition
	default:
		return ExitRuntime
	}
}

// fail 输出 [ERR] 并把 core 错误映射成退出码。
func fail(env Env, err error) int {
	if env.JSON {
		return emitJSONError(env, err)
	}
	fmt.Fprintf(env.Stderr, "[ERR]  %v\n", err)
	return exitForError(err)
}

// usageFail 输出用法错误并返回退出码 1（不走 core 错误类型）。
func usageFail(env Env, format string, args ...any) int {
	err := fmt.Errorf(format, args...)
	if env.JSON {
		return emitUsageJSONError(env, err)
	}
	fmt.Fprintf(env.Stderr, "[ERR]  %v\n", err)
	return ExitUsage
}

// newListCommand 构造 neca list。
//
// 输出契约（开发文档 §6.3）：表体与 [INFO] CRL 行与旧脚本逐字节一致。
func newListCommand() Command {
	return Command{
		Name:    "list",
		Summary: "列出证书（状态/序列号/平台/到期）",
		Run: func(env Env) int {
			if len(env.Args) > 0 {
				return usageFail(env, "list 不接受参数，收到: %v", env.Args)
			}
			deps, err := newCoreDeps()
			if err != nil {
				return fail(env, err)
			}
			result, err := core.ListCerts(context.Background(), deps.cfg, deps.store, deps.oss)
			if err != nil {
				return fail(env, err)
			}
			if env.JSON {
				certs := make([]map[string]any, 0, len(result.Certs))
				for _, cert := range result.Certs {
					certs = append(certs, map[string]any{
						"cn": cert.CN, "status": cert.Status, "serial": cert.Serial,
						"platforms": cert.Platforms, "expires": cert.Expires, "note": cert.Note,
					})
				}
				return emitJSON(env, "list", "", nil, map[string]any{"certs": certs, "crlRevoked": result.CRLRevoked})
			}

			rows := [][]string{{"CN", "状态", "序列号", "平台", "到期", "备注"}}
			for _, cert := range result.Certs {
				rows = append(rows, []string{cert.CN, cert.Status, cert.Serial, cert.Platforms, cert.Expires, cert.Note})
			}
			fmt.Fprint(env.Stdout, core.FormatTable(rows))
			fmt.Fprintf(env.Stdout, "[INFO] CRL 吊销条目: %d\n", result.CRLRevoked)
			return ExitOK
		},
	}
}

// newVerifyCommand 构造 neca verify [CN...]。
//
// 告警写 stderr、成功行写 stdout，与旧脚本 verify_p12 一致；
// 存在告警时退出码仍为 0（旧脚本行为）。
func newVerifyCommand() Command {
	return Command{
		Name:    "verify",
		Summary: "检查客户端 p12（3DES/证书数/密码长度/证书链）",
		Run: func(env Env) int {
			deps, err := newCoreDeps()
			if err != nil {
				return fail(env, err)
			}
			result, err := core.VerifyClients(context.Background(), deps.cfg, deps.oss, env.Args)
			if err != nil {
				return fail(env, err)
			}
			if env.JSON {
				reports := make([]map[string]any, 0, len(result.Reports))
				var warnings []string
				for _, report := range result.Reports {
					reports = append(reports, map[string]any{
						"cn": report.CN, "ok": report.OKMessage, "warnings": report.Warnings,
						"chainChecked": report.ChainChecked, "chainOK": report.ChainOK, "chainMessage": report.ChainMessage,
					})
					warnings = append(warnings, report.Warnings...)
				}
				return emitJSON(env, "verify", "", warnings, map[string]any{"reports": reports})
			}
			for _, report := range result.Reports {
				for _, warning := range report.Warnings {
					fmt.Fprintf(env.Stderr, "[WARN] %s\n", warning)
				}
				if report.OKMessage != "" {
					fmt.Fprintf(env.Stdout, "[OK]   %s\n", report.OKMessage)
				}
			}
			return ExitOK
		},
	}
}

// newExportCommand 构造 neca cert export issued|revoked [--out F] [--gpg-recipient FPR]。
func newExportCommand() Command {
	return Command{
		Name:    "export",
		Summary: "导出证书清单 CSV（issued | revoked；可 GPG 公钥加密）",
		Run: func(env Env) int {
			parsed, err := parseExportArgs(env.Args)
			if err != nil {
				return usageFail(env, "%v", err)
			}
			deps, err := newCoreDeps()
			if err != nil {
				return fail(env, err)
			}
			result, err := core.ExportCertsWithOptions(context.Background(), deps.cfg, deps.store, deps.oss, parsed.Kind, parsed.OutPath, core.ExportOptions{
				GPG: core.GPGEncryptOptions{Recipients: parsed.Recipients, HomeDir: parsed.GPGHome},
			})
			if err != nil {
				return fail(env, err)
			}
			if env.JSON {
				return emitJSON(env, "export", "", nil, map[string]any{
					"kind": string(parsed.Kind), "path": result.Path, "encrypted": result.Encrypted, "recipients": result.Recipients,
				})
			}
			label := "已签发"
			if parsed.Kind == core.ExportRevoked {
				label = "已吊销"
			}
			suffix := ""
			if result.Encrypted {
				suffix = "（GPG 公钥加密）"
			}
			fmt.Fprintf(env.Stdout, "[OK]   已导出%s证书%s: %s\n", label, suffix, result.Path)
			return ExitOK
		},
	}
}

// exportArgs 是 export 子命令的参数。
type exportArgs struct {
	Kind       core.ExportKind
	OutPath    string
	Recipients []string
	GPGHome    string
}

// parseExportArgs 解析 export 的位置参数、--out 与 GPG 选项。
//
// 语法：export issued|revoked [--out 文件] [--gpg-recipient 指纹]... [--gpg-homedir 目录]。
func parseExportArgs(args []string) (exportArgs, error) {
	var parsed exportArgs
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "issued":
			if parsed.Kind != "" {
				return exportArgs{}, fmt.Errorf("导出类型只能指定一次")
			}
			parsed.Kind = core.ExportIssued
		case "revoked":
			if parsed.Kind != "" {
				return exportArgs{}, fmt.Errorf("导出类型只能指定一次")
			}
			parsed.Kind = core.ExportRevoked
		case "--out":
			if index+1 >= len(args) {
				return exportArgs{}, fmt.Errorf("--out 缺少文件路径")
			}
			parsed.OutPath = args[index+1]
			index++
		case "--gpg-recipient":
			if index+1 >= len(args) {
				return exportArgs{}, fmt.Errorf("--gpg-recipient 缺少公钥指纹")
			}
			parsed.Recipients = append(parsed.Recipients, args[index+1])
			index++
		case "--gpg-homedir":
			if index+1 >= len(args) {
				return exportArgs{}, fmt.Errorf("--gpg-homedir 缺少目录")
			}
			parsed.GPGHome = args[index+1]
			index++
		default:
			return exportArgs{}, fmt.Errorf("未知参数: %s（用法: export issued|revoked [--out 文件] [--gpg-recipient 指纹]...）", args[index])
		}
	}
	if parsed.Kind == "" {
		return exportArgs{}, fmt.Errorf("缺少导出类型（issued 或 revoked）")
	}
	return parsed, nil
}

// newIndexCommand 构造 neca index sync。
func newIndexCommand() Command {
	return Command{
		Name:    "index",
		Summary: "索引维护（index sync：补索引与元数据）",
		Run: func(env Env) int {
			if len(env.Args) == 0 {
				return usageFail(env, "缺少子命令（用法: index sync）")
			}
			if env.Args[0] != "sync" {
				return usageFail(env, "未知子命令: index %s（当前仅支持 index sync）", env.Args[0])
			}
			if len(env.Args) > 1 {
				return usageFail(env, "index sync 不接受参数，收到: %v", env.Args[1:])
			}
			deps, err := newCoreDeps()
			if err != nil {
				return fail(env, err)
			}
			result, err := core.SyncIndex(context.Background(), deps.cfg, deps.store, deps.oss)
			if err != nil {
				return fail(env, err)
			}
			if env.JSON {
				return emitJSON(env, "index-sync", "", nil, map[string]any{"addedIndex": result.AddedIndex})
			}
			for _, file := range result.AddedIndex {
				fmt.Fprintf(env.Stdout, "[OK]   索引补充: %s\n", file)
			}
			fmt.Fprintln(env.Stdout, "[OK]   索引同步完成")
			return ExitOK
		},
	}
}
