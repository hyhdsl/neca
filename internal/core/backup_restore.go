// 本文件实现加密备份的安全 staging 恢复：先写入新目录，校验通过后原子改名。
package core

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// BackupRestoreOptions 控制一次 staging 恢复。
type BackupRestoreOptions struct {
	ArchivePath string // 待恢复的 .tar.gz.gpg
	OutPath     string // 必须尚不存在的新目录
	GPGHome     string // 可选 GNUPGHOME
	Executable  string // 默认 gpg
}

// BackupRestoreResult 是恢复结果摘要；不包含归档内敏感内容。
type BackupRestoreResult struct {
	Path              string
	OutPath           string
	Files             int
	Bytes             int64
	Includes          []string
	ManifestCreatedAt string
	ChecksumPath      string
	ChecksumVerified  bool
}

// RestoreBackup 校验并恢复加密备份到 OutPath。
//
// 恢复只写入同目录下的临时 staging 目录；全部校验、manifest 检查和链接检查通过后，
// 才把 staging 原子改名为 OutPath。任何失败都会删除 staging，不留下半成品目标。
func RestoreBackup(ctx context.Context, opts BackupRestoreOptions) (*BackupRestoreResult, error) {
	if strings.TrimSpace(opts.ArchivePath) == "" {
		return nil, usagef("备份恢复", "缺少 --archive 备份文件路径")
	}
	archive, err := filepath.Abs(opts.ArchivePath)
	if err != nil {
		return nil, usagef("备份恢复", "备份文件路径无效: %v", err)
	}
	info, err := os.Lstat(archive)
	if err != nil {
		return nil, preconditionf("备份恢复", "备份文件不存在或不可读取: %s", archive)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, preconditionf("备份恢复", "备份文件必须是普通文件且不能是符号链接: %s", archive)
	}
	if strings.TrimSpace(opts.OutPath) == "" {
		return nil, usagef("备份恢复", "缺少 --out 恢复目录")
	}
	out, err := filepath.Abs(opts.OutPath)
	if err != nil {
		return nil, usagef("备份恢复", "恢复目录路径无效: %v", err)
	}
	out = filepath.Clean(out)
	if filepath.Dir(out) == out {
		return nil, usagef("备份恢复", "恢复目录不能是文件系统根目录: %s", out)
	}
	base := filepath.Base(out)
	if base == "." || base == ".." {
		return nil, usagef("备份恢复", "恢复目录名称无效: %s", out)
	}
	parent := filepath.Dir(out)
	parentInfo, err := os.Stat(parent)
	if err != nil || !parentInfo.IsDir() {
		return nil, preconditionf("备份恢复", "恢复目录的父目录不存在或不是目录: %s", parent)
	}
	if _, err := os.Lstat(out); err == nil {
		return nil, preconditionf("备份恢复", "恢复目录已存在，拒绝覆盖: %s", out)
	} else if !os.IsNotExist(err) {
		return nil, runtimef("备份恢复", "检查恢复目录: %v", err)
	}

	checksumPath, checksumVerified, err := verifyBackupChecksum(archive)
	if err != nil {
		return nil, err
	}
	temp, err := os.MkdirTemp(parent, "."+base+".restore-*")
	if err != nil {
		return nil, runtimef("备份恢复", "创建 staging 目录: %v", err)
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(temp)
		}
	}()

	sink := &restoreSink{root: temp}
	manifest, files, bytes, err := decryptBackup(ctx, archive, BackupVerifyOptions{
		ArchivePath: archive, GPGHome: opts.GPGHome, Executable: opts.Executable,
	}, sink, "备份恢复")
	if err != nil {
		return nil, err
	}
	if err := sink.Finalize(); err != nil {
		return nil, runtimef("备份恢复", "完成恢复: %v", err)
	}
	if _, err := os.Lstat(out); err == nil {
		return nil, preconditionf("备份恢复", "恢复目录已存在，拒绝覆盖: %s", out)
	} else if !os.IsNotExist(err) {
		return nil, runtimef("备份恢复", "再次检查恢复目录: %v", err)
	}
	if err := os.Rename(temp, out); err != nil {
		return nil, runtimef("备份恢复", "原子移动到恢复目录: %v", err)
	}
	success = true
	return &BackupRestoreResult{
		Path: archive, OutPath: out, Files: files, Bytes: bytes,
		Includes: append([]string(nil), manifest.Includes...), ManifestCreatedAt: manifest.CreatedAt,
		ChecksumPath: checksumPath, ChecksumVerified: checksumVerified,
	}, nil
}

type restoreDir struct {
	path string
	mode os.FileMode
}

type restoreLink struct {
	path   string
	target string
}

type restoreSink struct {
	root  string
	dirs  []restoreDir
	links []restoreLink
}

func (s *restoreSink) AddDir(name string, mode os.FileMode) error {
	target, err := s.target(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(target, 0o700); err != nil {
		return fmt.Errorf("创建目录 %s: %w", name, err)
	}
	info, err := os.Lstat(target)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("创建目录 %s: 目标不是目录", name)
	}
	s.dirs = append(s.dirs, restoreDir{path: target, mode: restoreMode(mode, 0o700)})
	return nil
}

func (s *restoreSink) AddFile(name string, mode os.FileMode, r io.Reader) (int64, error) {
	target, err := s.target(name)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return 0, fmt.Errorf("创建文件父目录 %s: %w", name, err)
	}
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, fmt.Errorf("创建文件 %s: %w", name, err)
	}
	n, copyErr := io.Copy(file, r)
	closeErr := file.Close()
	if copyErr != nil {
		return 0, fmt.Errorf("写入文件 %s: %w", name, copyErr)
	}
	if closeErr != nil {
		return 0, fmt.Errorf("关闭文件 %s: %w", name, closeErr)
	}
	if err := os.Chmod(target, restoreMode(mode, 0o600)); err != nil {
		return 0, fmt.Errorf("设置文件权限 %s: %w", name, err)
	}
	return n, nil
}

func (s *restoreSink) AddSymlink(name, target string) error {
	path, err := s.target(name)
	if err != nil {
		return err
	}
	s.links = append(s.links, restoreLink{path: path, target: target})
	return nil
}

// Finalize 在全部普通文件写完后才创建符号链接，再按深度反向恢复目录权限。
func (s *restoreSink) Finalize() error {
	for _, link := range s.links {
		if err := os.MkdirAll(filepath.Dir(link.path), 0o700); err != nil {
			return fmt.Errorf("创建符号链接父目录 %s: %w", link.path, err)
		}
		if _, err := os.Lstat(link.path); err == nil {
			return fmt.Errorf("符号链接目标已存在: %s", link.path)
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("检查符号链接目标 %s: %w", link.path, err)
		}
		if err := os.Symlink(link.target, link.path); err != nil {
			return fmt.Errorf("创建符号链接 %s: %w", link.path, err)
		}
	}
	sort.Slice(s.dirs, func(i, j int) bool { return len(s.dirs[i].path) > len(s.dirs[j].path) })
	for _, dir := range s.dirs {
		if err := os.Chmod(dir.path, dir.mode); err != nil {
			return fmt.Errorf("设置目录权限 %s: %w", dir.path, err)
		}
	}
	return nil
}

func (s *restoreSink) target(name string) (string, error) {
	clean, err := normalizeBackupEntryName(name)
	if err != nil {
		return "", err
	}
	target := filepath.Join(s.root, filepath.FromSlash(clean))
	rel, err := filepath.Rel(s.root, target)
	if err != nil {
		return "", fmt.Errorf("解析归档路径 %s: %w", name, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("归档路径越界: %s", name)
	}
	return target, nil
}

func restoreMode(mode, fallback os.FileMode) os.FileMode {
	perm := mode.Perm() & 0o777
	if perm == 0 {
		return fallback
	}
	return perm
}
