// 本文件创建经 GPG 公钥加密的 neca 备份 tar.gz 归档。
package core

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultBackupIncludes 是默认备份的相对路径；缺失的可选项会跳过，pki 必须存在。
var DefaultBackupIncludes = []string{
	"config", "pki", "clients", "downloads", "swanctl", "web-secrets",
	".env", "neca.env", "docker-compose.neca.yml", "neca.json",
}

const backupManifestName = "neca-backup-manifest.json"

// BackupOptions 是一次加密备份的参数。
type BackupOptions struct {
	Root     string            // 备份根目录，必须是绝对/可解析目录
	Includes []string          // 相对路径；空值用 DefaultBackupIncludes
	OutPath  string            // 输出 .tar.gz.gpg
	GPG      GPGEncryptOptions // 公钥接收者与可选 keyring
	Now      time.Time         // 可注入时间；零值用当前时间
}

// BackupResult 是备份结果摘要，不包含归档内的敏感内容。
type BackupResult struct {
	Path     string   `json:"path"`
	Files    int      `json:"files"`
	Bytes    int64    `json:"bytes"`
	Includes []string `json:"includes"`
	Skipped  []string `json:"skipped,omitempty"`
}

type backupManifest struct {
	Format    string   `json:"format"`
	CreatedAt string   `json:"createdAt"`
	Includes  []string `json:"includes"`
}

// CreateBackup 把指定相对路径打包为 tar.gz，并在写入磁盘前经 GPG 公钥加密。
func CreateBackup(ctx context.Context, opts BackupOptions) (*BackupResult, error) {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, usagef("备份", "备份根目录无效: %v", err)
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		return nil, usagef("备份", "备份根目录不存在或不是目录: %s", root)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, usagef("备份", "备份根目录不能是符号链接: %s", root)
	}
	if strings.TrimSpace(opts.OutPath) == "" {
		return nil, usagef("备份", "缺少 --out 输出文件路径")
	}
	outPath, err := filepath.Abs(opts.OutPath)
	if err != nil {
		return nil, usagef("备份", "输出路径无效: %v", err)
	}
	if pathInside(root, outPath) {
		return nil, usagef("备份", "输出文件不能放在备份根目录内，避免把正在写入的归档打包进去")
	}

	rawIncludes := opts.Includes
	defaulted := len(rawIncludes) == 0
	if defaulted {
		rawIncludes = append([]string(nil), DefaultBackupIncludes...)
	}
	selected := make([]string, 0, len(rawIncludes))
	skipped := make([]string, 0)
	seen := make(map[string]bool)
	for _, raw := range rawIncludes {
		rel := filepath.Clean(strings.TrimSpace(raw))
		if rel == "" || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, usagef("备份", "备份路径必须是根目录内的相对路径: %q", raw)
		}
		if seen[rel] {
			continue
		}
		seen[rel] = true
		target := filepath.Join(root, rel)
		if !pathInside(root, target) {
			return nil, usagef("备份", "备份路径越界: %q", raw)
		}
		if _, err := os.Lstat(target); err != nil {
			if os.IsNotExist(err) {
				skipped = append(skipped, rel)
				continue
			}
			return nil, runtimef("备份", "检查备份路径 %s: %v", rel, err)
		}
		selected = append(selected, rel)
	}
	if len(selected) == 0 {
		return nil, preconditionf("备份", "没有可备份的路径（根目录 %s）", root)
	}
	if defaulted && !seen["pki"] {
		return nil, preconditionf("备份", "默认备份根目录缺少 pki，请检查 --root")
	}
	if defaulted {
		if _, err := os.Stat(filepath.Join(root, "pki", "ca.key")); err != nil {
			return nil, preconditionf("备份", "默认备份缺少 pki/ca.key，请检查 --root 或用 --include 明确范围")
		}
	}

	writer, err := NewGPGEncryptWriter(ctx, opts.GPG, outPath)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			writer.Abort()
		}
	}()

	gz := gzip.NewWriter(writer)
	tw := tar.NewWriter(gz)
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	manifestData, err := json.MarshalIndent(backupManifest{
		Format: "neca-backup-v1", CreatedAt: now.UTC().Format(time.RFC3339), Includes: selected,
	}, "", "  ")
	if err != nil {
		return nil, runtimef("备份", "生成 manifest: %v", err)
	}
	manifestHeader := &tar.Header{
		Name: backupManifestName, Mode: 0o600, Size: int64(len(manifestData)),
		ModTime: now, Format: tar.FormatPAX,
	}
	if err := tw.WriteHeader(manifestHeader); err != nil {
		return nil, runtimef("备份", "写 manifest: %v", err)
	}
	if _, err := tw.Write(manifestData); err != nil {
		return nil, runtimef("备份", "写 manifest: %v", err)
	}

	files := 0
	for _, rel := range selected {
		count, err := writeBackupTree(ctx, tw, root, rel)
		if err != nil {
			return nil, err
		}
		files += count
	}
	if err := tw.Close(); err != nil {
		return nil, runtimef("备份", "关闭 tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		return nil, runtimef("备份", "关闭 gzip: %v", err)
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	success = true
	stat, err := os.Stat(outPath)
	if err != nil {
		return nil, runtimef("备份", "读取输出文件: %v", err)
	}
	return &BackupResult{
		Path: outPath, Files: files, Bytes: stat.Size(), Includes: selected, Skipped: skipped,
	}, nil
}

func writeBackupTree(ctx context.Context, tw *tar.Writer, root, rel string) (int, error) {
	files := 0
	base := filepath.Join(root, rel)
	err := filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		archiveRel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(archiveRel)
		if _, err := normalizeBackupEntryName(name); err != nil {
			return fmt.Errorf("备份路径名不安全: %w", err)
		}
		if name == backupManifestName {
			return fmt.Errorf("备份路径与保留名称冲突: %s", name)
		}
		var link string
		if info.Mode()&os.ModeSymlink != 0 {
			link, err = os.Readlink(path)
			if err != nil {
				return err
			}
			if err := validateBackupLink(name, link); err != nil {
				return fmt.Errorf("不安全符号链接: %w", err)
			}
		} else if !info.Mode().IsRegular() && !info.IsDir() {
			return nil
		}
		header, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		header.Name = name
		header.Format = tar.FormatPAX
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		if _, err := io.CopyN(tw, file, info.Size()); err != nil {
			return err
		}
		files++
		return nil
	})
	if err != nil {
		return 0, runtimef("备份", "打包 %s: %v", rel, err)
	}
	return files, nil
}

func pathInside(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
