// 本文件实现 neca backup create/verify/restore：GPG 公钥加密备份、sha256 边车、只读校验与 staging 恢复。
package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hyhdsl/neca/internal/core"
)

// newBackupCommand 构造 neca backup create/verify/restore。
func newBackupCommand() Command {
	return Command{
		Name:    "backup",
		Summary: "创建、校验或恢复 GPG 公钥加密备份（backup create|verify|restore）",
		Run: func(env Env) int {
			if len(env.Args) == 0 {
				return usageFail(env, "用法: backup create --gpg-recipient 指纹 --out 文件 [--root 目录] [--include 路径列表] [--gpg-homedir 目录]；backup verify --archive 文件 [--gpg-homedir 目录]；backup restore --archive 文件 --out 目录 [--gpg-homedir 目录]")
			}
			switch env.Args[0] {
			case "create":
				return runBackupCreate(env)
			case "verify":
				return runBackupVerify(env)
			case "restore":
				return runBackupRestore(env)
			default:
				return usageFail(env, "未知 backup 子命令: %s（可用: create, verify, restore）", env.Args[0])
			}
		},
	}
}

func runBackupCreate(env Env) int {
	opts, err := parseBackupArgs(env.Args[1:])
	if err != nil {
		return usageFail(env, "%v", err)
	}
	if err := requireRoot(); err != nil {
		return fail(env, err)
	}
	deps, err := newCoreDeps()
	if err != nil {
		return fail(env, err)
	}
	root := opts.Root
	if root == "" {
		root = filepath.Dir(deps.cfg.PKIDir)
	}
	result, err := core.CreateBackup(context.Background(), core.BackupOptions{
		Root: root, Includes: opts.Includes, OutPath: opts.OutPath,
		GPG: core.GPGEncryptOptions{Recipients: opts.Recipients, HomeDir: opts.GPGHome},
	})
	if err != nil {
		auditWrite(env, deps, "backup", "", "", "error")
		return fail(env, err)
	}
	var warnings []string
	checksumPath, checksum, sidecarErr := core.WriteSHA256Sidecar(result.Path)
	if sidecarErr != nil {
		warnings = append(warnings, "sha256 边车写入失败: "+sidecarErr.Error())
		fmt.Fprintf(env.Stderr, "[WARN] sha256 边车写入失败: %v\n", sidecarErr)
	}
	auditWrite(env, deps, "backup", "", "", "ok")
	if env.JSON {
		data := map[string]any{
			"operation": "create", "path": result.Path, "files": result.Files, "bytes": result.Bytes,
			"includes": result.Includes, "skipped": result.Skipped, "encrypted": true,
			"checksumPath": checksumPath, "sha256": checksum,
		}
		return emitJSON(env, "backup", "", warnings, data)
	}
	fmt.Fprintf(env.Stdout, "[OK]   已创建 GPG 公钥加密备份: %s（%d 个文件，%d 字节）\n", result.Path, result.Files, result.Bytes)
	if checksumPath != "" {
		fmt.Fprintf(env.Stdout, "[OK]   sha256 边车: %s\n", checksumPath)
	}
	for _, skipped := range result.Skipped {
		fmt.Fprintf(env.Stderr, "[WARN] 跳过不存在的路径: %s\n", skipped)
	}
	return ExitOK
}

func runBackupVerify(env Env) int {
	opts, err := parseBackupVerifyArgs(env.Args[1:])
	if err != nil {
		return usageFail(env, "%v", err)
	}
	if err := requireRoot(); err != nil {
		return fail(env, err)
	}
	result, err := core.VerifyBackup(context.Background(), core.BackupVerifyOptions{
		ArchivePath: opts.ArchivePath, GPGHome: opts.GPGHome,
	})
	if err != nil {
		return fail(env, err)
	}
	if env.JSON {
		return emitJSON(env, "backup", "", nil, map[string]any{
			"operation": "verify", "path": result.Path, "files": result.Files, "bytes": result.Bytes,
			"includes": result.Includes, "manifestCreatedAt": result.ManifestCreatedAt,
			"checksumPath": result.ChecksumPath, "checksumVerified": result.ChecksumVerified,
		})
	}
	fmt.Fprintf(env.Stdout, "[OK]   备份校验通过: %s（%d 个文件，%d 字节，解压后）\n", result.Path, result.Files, result.Bytes)
	if result.ChecksumVerified {
		fmt.Fprintf(env.Stdout, "[OK]   sha256 校验和通过: %s\n", result.ChecksumPath)
	} else if result.ChecksumPath == "" {
		fmt.Fprintln(env.Stdout, "[INFO] 未找到 .sha256 边车；已校验 GPG/tar/manifest")
	}
	return ExitOK
}

func runBackupRestore(env Env) int {
	opts, err := parseBackupRestoreArgs(env.Args[1:])
	if err != nil {
		return usageFail(env, "%v", err)
	}
	if err := requireRoot(); err != nil {
		return fail(env, err)
	}
	result, err := core.RestoreBackup(context.Background(), core.BackupRestoreOptions{
		ArchivePath: opts.ArchivePath, OutPath: opts.OutPath, GPGHome: opts.GPGHome,
	})
	if err != nil {
		return fail(env, err)
	}
	if env.JSON {
		return emitJSON(env, "backup", "", nil, map[string]any{
			"operation": "restore", "path": result.Path, "outPath": result.OutPath,
			"files": result.Files, "bytes": result.Bytes, "includes": result.Includes,
			"manifestCreatedAt": result.ManifestCreatedAt, "checksumPath": result.ChecksumPath,
			"checksumVerified": result.ChecksumVerified,
		})
	}
	fmt.Fprintf(env.Stdout, "[OK]   备份已恢复到: %s（%d 个文件，%d 字节）\n", result.OutPath, result.Files, result.Bytes)
	if result.ChecksumVerified {
		fmt.Fprintf(env.Stdout, "[OK]   sha256 校验和通过: %s\n", result.ChecksumPath)
	} else if result.ChecksumPath == "" {
		fmt.Fprintln(env.Stdout, "[INFO] 未找到 .sha256 边车；已校验 GPG/tar/manifest")
	}
	fmt.Fprintln(env.Stdout, "[INFO] 恢复目录为独立 staging；确认内容后再替换生产数据")
	return ExitOK
}

type backupArgs struct {
	Root       string
	OutPath    string
	Includes   []string
	Recipients []string
	GPGHome    string
}

func parseBackupArgs(args []string) (backupArgs, error) {
	var parsed backupArgs
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--root":
			if index+1 >= len(args) {
				return backupArgs{}, fmt.Errorf("--root 缺少目录")
			}
			parsed.Root = args[index+1]
			index++
		case "--out":
			if index+1 >= len(args) {
				return backupArgs{}, fmt.Errorf("--out 缺少文件路径")
			}
			parsed.OutPath = args[index+1]
			index++
		case "--include":
			if index+1 >= len(args) {
				return backupArgs{}, fmt.Errorf("--include 缺少路径列表")
			}
			for _, part := range strings.Split(args[index+1], ",") {
				if part = strings.TrimSpace(part); part != "" {
					parsed.Includes = append(parsed.Includes, part)
				}
			}
			index++
		case "--gpg-recipient":
			if index+1 >= len(args) {
				return backupArgs{}, fmt.Errorf("--gpg-recipient 缺少公钥指纹")
			}
			parsed.Recipients = append(parsed.Recipients, args[index+1])
			index++
		case "--gpg-homedir":
			if index+1 >= len(args) {
				return backupArgs{}, fmt.Errorf("--gpg-homedir 缺少目录")
			}
			parsed.GPGHome = args[index+1]
			index++
		default:
			return backupArgs{}, fmt.Errorf("未知参数: %s（用法: backup create --gpg-recipient 指纹 --out 文件）", args[index])
		}
	}
	if strings.TrimSpace(parsed.OutPath) == "" {
		return backupArgs{}, fmt.Errorf("缺少 --out 输出文件路径")
	}
	if len(parsed.Recipients) == 0 {
		return backupArgs{}, fmt.Errorf("缺少 --gpg-recipient 公钥指纹")
	}
	return parsed, nil
}

type backupRestoreArgs struct {
	ArchivePath string
	OutPath     string
	GPGHome     string
}

func parseBackupRestoreArgs(args []string) (backupRestoreArgs, error) {
	var parsed backupRestoreArgs
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--archive":
			if index+1 >= len(args) {
				return backupRestoreArgs{}, fmt.Errorf("--archive 缺少文件路径")
			}
			parsed.ArchivePath = args[index+1]
			index++
		case "--out":
			if index+1 >= len(args) {
				return backupRestoreArgs{}, fmt.Errorf("--out 缺少恢复目录")
			}
			parsed.OutPath = args[index+1]
			index++
		case "--gpg-homedir":
			if index+1 >= len(args) {
				return backupRestoreArgs{}, fmt.Errorf("--gpg-homedir 缺少目录")
			}
			parsed.GPGHome = args[index+1]
			index++
		default:
			return backupRestoreArgs{}, fmt.Errorf("未知参数: %s（用法: backup restore --archive 文件 --out 目录 [--gpg-homedir 目录]）", args[index])
		}
	}
	if strings.TrimSpace(parsed.ArchivePath) == "" {
		return backupRestoreArgs{}, fmt.Errorf("缺少 --archive 备份文件路径")
	}
	if strings.TrimSpace(parsed.OutPath) == "" {
		return backupRestoreArgs{}, fmt.Errorf("缺少 --out 恢复目录")
	}
	return parsed, nil
}

type backupVerifyArgs struct {
	ArchivePath string
	GPGHome     string
}

func parseBackupVerifyArgs(args []string) (backupVerifyArgs, error) {
	var parsed backupVerifyArgs
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "--archive":
			if index+1 >= len(args) {
				return backupVerifyArgs{}, fmt.Errorf("--archive 缺少文件路径")
			}
			parsed.ArchivePath = args[index+1]
			index++
		case "--gpg-homedir":
			if index+1 >= len(args) {
				return backupVerifyArgs{}, fmt.Errorf("--gpg-homedir 缺少目录")
			}
			parsed.GPGHome = args[index+1]
			index++
		default:
			return backupVerifyArgs{}, fmt.Errorf("未知参数: %s（用法: backup verify --archive 文件 [--gpg-homedir 目录]）", args[index])
		}
	}
	if strings.TrimSpace(parsed.ArchivePath) == "" {
		return backupVerifyArgs{}, fmt.Errorf("缺少 --archive 备份文件路径")
	}
	return parsed, nil
}
