// 本文件实现加密备份的流式校验、归档结构校验与 sha256 边车。
package core

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	backupChecksumSuffix  = ".sha256"
	backupManifestFormat  = "neca-backup-v1"
	maxBackupManifestSize = 1 << 20
)

// BackupVerifyOptions 控制一次加密备份的只读校验。
type BackupVerifyOptions struct {
	ArchivePath string // 待校验的 .tar.gz.gpg 文件
	GPGHome     string // 可选 GNUPGHOME；必须是已存在目录
	Executable  string // 默认 gpg
}

// backupEntrySink 接收已通过路径与符号链接基础校验的归档条目；nil 表示只校验不落盘。manifest includes 在流结束后统一校验，失败时由调用方清理 staging。
type backupEntrySink interface {
	AddDir(name string, mode os.FileMode) error
	AddFile(name string, mode os.FileMode, r io.Reader) (int64, error)
	AddSymlink(name, target string) error
}

// BackupVerifyResult 是备份校验结果；不包含归档内文件内容。
type BackupVerifyResult struct {
	Path              string   `json:"path"`
	Files             int      `json:"files"`
	Bytes             int64    `json:"bytes"`
	Includes          []string `json:"includes"`
	ManifestCreatedAt string   `json:"manifestCreatedAt,omitempty"`
	ChecksumPath      string   `json:"checksumPath,omitempty"`
	ChecksumVerified  bool     `json:"checksumVerified"`
}

type backupArchiveManifest struct {
	Format    string   `json:"format"`
	CreatedAt string   `json:"createdAt"`
	Includes  []string `json:"includes"`
}

// VerifyBackup 校验备份文件、可选 sha256 边车、GPG 解密与 tar/gzip/manifest 结构。
//
// 校验只读取归档并在内存中流式解析，不写出明文文件，也不修改目标目录。
func VerifyBackup(ctx context.Context, opts BackupVerifyOptions) (*BackupVerifyResult, error) {
	if strings.TrimSpace(opts.ArchivePath) == "" {
		return nil, usagef("备份校验", "缺少 --archive 备份文件路径")
	}
	archive, err := filepath.Abs(opts.ArchivePath)
	if err != nil {
		return nil, usagef("备份校验", "备份文件路径无效: %v", err)
	}
	info, err := os.Lstat(archive)
	if err != nil {
		return nil, preconditionf("备份校验", "备份文件不存在或不可读取: %s", archive)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, preconditionf("备份校验", "备份文件必须是普通文件且不能是符号链接: %s", archive)
	}

	result := &BackupVerifyResult{Path: archive}
	checksumPath, verified, err := verifyBackupChecksum(archive)
	if err != nil {
		return nil, err
	}
	if checksumPath != "" {
		result.ChecksumPath = checksumPath
		result.ChecksumVerified = verified
	}

	manifest, files, bytes, err := verifyEncryptedBackup(ctx, archive, opts)
	if err != nil {
		return nil, err
	}
	result.Files = files
	result.Bytes = bytes
	result.Includes = append([]string(nil), manifest.Includes...)
	result.ManifestCreatedAt = manifest.CreatedAt
	return result, nil
}

// WriteSHA256Sidecar 为已有文件生成 <file>.sha256，标准 sha256sum 格式、0600、原子写入。
func WriteSHA256Sidecar(archivePath string) (string, string, error) {
	if strings.TrimSpace(archivePath) == "" {
		return "", "", usagef("备份校验", "缺少备份文件路径")
	}
	abs, err := filepath.Abs(archivePath)
	if err != nil {
		return "", "", usagef("备份校验", "备份文件路径无效: %v", err)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return "", "", preconditionf("备份校验", "备份文件不存在: %s", abs)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", "", preconditionf("备份校验", "备份文件必须是普通文件且不能是符号链接: %s", abs)
	}
	sidecar := abs + backupChecksumSuffix
	if _, err := os.Lstat(sidecar); err == nil {
		return "", "", preconditionf("备份校验", "sha256 边车已存在，拒绝覆盖: %s", sidecar)
	} else if !os.IsNotExist(err) {
		return "", "", runtimef("备份校验", "检查 sha256 边车: %v", err)
	}
	sum, err := sha256File(abs)
	if err != nil {
		return "", "", err
	}
	base := filepath.Base(abs)
	if strings.ContainsAny(base, "\r\n") || strings.Contains(base, "\\") || strings.HasPrefix(base, "*") {
		return "", "", preconditionf("备份校验", "备份文件名包含不支持的字符，无法生成 sha256 边车: %s", base)
	}
	if err := writeAtomicFile(sidecar, []byte(formatSHA256Line(sum, base)), 0o600); err != nil {
		return "", "", err
	}
	return sidecar, sum, nil
}

func verifyBackupChecksum(archive string) (string, bool, error) {
	sidecar := archive + backupChecksumSuffix
	info, err := os.Lstat(sidecar)
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, runtimef("备份校验", "检查 sha256 边车: %v", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", false, preconditionf("备份校验", "sha256 边车必须是普通文件且不能是符号链接: %s", sidecar)
	}
	if info.Size() > 4096 {
		return "", false, preconditionf("备份校验", "sha256 边车过大: %s", sidecar)
	}
	data, err := os.ReadFile(sidecar)
	if err != nil {
		return "", false, runtimef("备份校验", "读取 sha256 边车: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 || strings.TrimSpace(lines[0]) == "" {
		return "", false, preconditionf("备份校验", "sha256 边车格式无效: %s", sidecar)
	}
	fields := strings.Fields(lines[0])
	if len(fields) == 0 || len(fields[0]) != sha256.Size*2 {
		return "", false, preconditionf("备份校验", "sha256 边车格式无效: %s", sidecar)
	}
	expected, err := hex.DecodeString(strings.ToLower(fields[0]))
	if err != nil || len(expected) != sha256.Size {
		return "", false, preconditionf("备份校验", "sha256 边车校验和无效: %s", sidecar)
	}
	actual, err := sha256File(archive)
	if err != nil {
		return "", false, err
	}
	if !strings.EqualFold(actual, fields[0]) {
		return "", false, preconditionf("备份校验", "sha256 校验和不匹配: %s", sidecar)
	}
	return sidecar, true, nil
}

func verifyEncryptedBackup(ctx context.Context, archive string, opts BackupVerifyOptions) (*backupArchiveManifest, int, int64, error) {
	return decryptBackup(ctx, archive, opts, nil, "备份校验")
}

func decryptBackup(ctx context.Context, archive string, opts BackupVerifyOptions, sink backupEntrySink, operation string) (*backupArchiveManifest, int, int64, error) {
	home, err := normalizeGPGHomeFor(opts.GPGHome, operation)
	if err != nil {
		return nil, 0, 0, err
	}
	exe, err := gpgExecutableFor(opts.Executable, operation)
	if err != nil {
		return nil, 0, 0, err
	}
	cmd := exec.CommandContext(ctx, exe, "--batch", "--no-tty", "--quiet", "--decrypt", archive)
	cmd.Env = gpgEnvironment(home)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, 0, 0, runtimef(operation, "创建 gpg stdout: %v", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, 0, 0, runtimef(operation, "启动 gpg: %v", err)
	}
	manifest, files, bytes, parseErr := parseBackupStream(stdout, sink)
	if parseErr != nil {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = stdout.Close()
		_ = cmd.Wait()
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return nil, 0, 0, preconditionf(operation, "%v（gpg: %s）", parseErr, gpgError(detail))
		}
		return nil, 0, 0, preconditionf(operation, "%v", parseErr)
	}
	if err := cmd.Wait(); err != nil {
		return nil, 0, 0, preconditionf(operation, "gpg 解密失败: %v: %s", err, gpgError(stderr.String()))
	}
	return manifest, files, bytes, nil
}

func parseBackupStream(r io.Reader, sink backupEntrySink) (*backupArchiveManifest, int, int64, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("gzip 头无效: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var manifest *backupArchiveManifest
	seen := make(map[string]bool)
	entries := make([]string, 0)
	files := 0
	var bytes int64
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, 0, 0, fmt.Errorf("tar 结构无效: %w", err)
		}
		name, err := normalizeBackupEntryName(header.Name)
		if err != nil {
			return nil, 0, 0, err
		}
		if seen[name] {
			return nil, 0, 0, fmt.Errorf("归档条目重复: %s", name)
		}
		seen[name] = true
		entries = append(entries, name)

		switch header.Typeflag {
		case tar.TypeReg, tar.TypeRegA:
			if name == backupManifestName {
				if manifest != nil {
					return nil, 0, 0, fmt.Errorf("归档包含多个 manifest")
				}
				parsed, err := readBackupManifest(tr)
				if err != nil {
					return nil, 0, 0, err
				}
				manifest = parsed
				continue
			}
			var n int64
			if sink == nil {
				n, err = io.Copy(io.Discard, tr)
			} else {
				n, err = sink.AddFile(name, header.FileInfo().Mode(), tr)
			}
			if err != nil {
				return nil, 0, 0, fmt.Errorf("读取归档文件 %s: %w", name, err)
			}
			files++
			bytes += n
		case tar.TypeDir:
			if name == backupManifestName {
				return nil, 0, 0, fmt.Errorf("manifest 名称冲突: %s", name)
			}
			if sink != nil {
				if err := sink.AddDir(name, header.FileInfo().Mode()); err != nil {
					return nil, 0, 0, fmt.Errorf("创建归档目录 %s: %w", name, err)
				}
			}
		case tar.TypeSymlink:
			if name == backupManifestName {
				return nil, 0, 0, fmt.Errorf("manifest 名称冲突: %s", name)
			}
			if err := validateBackupLink(name, header.Linkname); err != nil {
				return nil, 0, 0, err
			}
			if sink != nil {
				if err := sink.AddSymlink(name, header.Linkname); err != nil {
					return nil, 0, 0, fmt.Errorf("记录归档符号链接 %s: %w", name, err)
				}
			}
		default:
			return nil, 0, 0, fmt.Errorf("归档包含不支持的条目类型 %d: %s", header.Typeflag, name)
		}
	}
	if manifest == nil {
		return nil, 0, 0, fmt.Errorf("归档缺少 %s", backupManifestName)
	}
	for _, entry := range entries {
		if entry == backupManifestName {
			continue
		}
		if !backupEntryIncluded(entry, manifest.Includes) {
			return nil, 0, 0, fmt.Errorf("归档条目不在 manifest includes 中: %s", entry)
		}
	}
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return nil, 0, 0, fmt.Errorf("gzip 尾部校验失败: %w", err)
	}
	return manifest, files, bytes, nil
}

func readBackupManifest(r io.Reader) (*backupArchiveManifest, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBackupManifestSize+1))
	if err != nil {
		return nil, fmt.Errorf("读取 manifest: %w", err)
	}
	if len(data) > maxBackupManifestSize {
		return nil, fmt.Errorf("manifest 超过 %d 字节", maxBackupManifestSize)
	}
	var manifest backupArchiveManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("解析 manifest: %w", err)
	}
	if manifest.Format != backupManifestFormat {
		return nil, fmt.Errorf("manifest format 无效: %q", manifest.Format)
	}
	if strings.TrimSpace(manifest.CreatedAt) == "" {
		return nil, fmt.Errorf("manifest 缺少 createdAt")
	}
	if _, err := time.Parse(time.RFC3339, manifest.CreatedAt); err != nil {
		return nil, fmt.Errorf("manifest createdAt 无效: %w", err)
	}
	if len(manifest.Includes) == 0 {
		return nil, fmt.Errorf("manifest includes 为空")
	}
	seen := make(map[string]bool)
	for _, raw := range manifest.Includes {
		name, err := normalizeBackupEntryName(raw)
		if err != nil {
			return nil, fmt.Errorf("manifest include 无效 %q: %w", raw, err)
		}
		if name == backupManifestName {
			return nil, fmt.Errorf("manifest include 不能使用保留名称: %s", name)
		}
		if seen[name] {
			return nil, fmt.Errorf("manifest include 重复: %s", name)
		}
		seen[name] = true
	}
	return &manifest, nil
}

func normalizeBackupEntryName(raw string) (string, error) {
	if raw == "" || strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("归档条目名称为空或含 NUL")
	}
	if strings.Contains(raw, "\\") {
		return "", fmt.Errorf("归档条目名称不能包含反斜杠: %q", raw)
	}
	trimmed := strings.TrimSuffix(raw, "/")
	if trimmed == "" {
		return "", fmt.Errorf("归档条目名称为空")
	}
	if path.IsAbs(trimmed) || (len(trimmed) >= 2 && trimmed[1] == ':') {
		return "", fmt.Errorf("归档条目不能是绝对路径: %q", raw)
	}
	clean := path.Clean(trimmed)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("归档条目越界: %q", raw)
	}
	if clean != trimmed {
		return "", fmt.Errorf("归档条目不是规范路径: %q", raw)
	}
	return clean, nil
}

func validateBackupLink(name, target string) error {
	if target == "" || strings.ContainsRune(target, 0) || strings.Contains(target, "\\") {
		return fmt.Errorf("符号链接目标无效: %s -> %q", name, target)
	}
	if path.IsAbs(target) || (len(target) >= 2 && target[1] == ':') {
		return fmt.Errorf("符号链接不能指向绝对路径: %s -> %s", name, target)
	}
	clean := path.Clean(target)
	if clean == "." || clean == ".." {
		return fmt.Errorf("符号链接目标越界: %s -> %s", name, target)
	}
	resolved := path.Clean(path.Join(path.Dir(name), clean))
	if resolved == ".." || strings.HasPrefix(resolved, "../") {
		return fmt.Errorf("符号链接目标越界: %s -> %s", name, target)
	}
	return nil
}

func backupEntryIncluded(entry string, includes []string) bool {
	for _, raw := range includes {
		include, err := normalizeBackupEntryName(raw)
		if err != nil {
			continue
		}
		if entry == include || strings.HasPrefix(entry, include+"/") {
			return true
		}
	}
	return false
}

func sha256File(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", runtimef("备份校验", "打开文件计算 sha256: %v", err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", runtimef("备份校验", "计算 sha256: %v", err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func formatSHA256Line(sum, name string) string {
	return sum + "  " + name + "\n"
}

func writeAtomicFile(target string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return runtimef("备份校验", "创建目录 %s: %v", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".neca-sidecar-*.tmp")
	if err != nil {
		return runtimef("备份校验", "创建临时文件: %v", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return runtimef("备份校验", "设置临时文件权限: %v", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return runtimef("备份校验", "写入临时文件: %v", err)
	}
	if err := tmp.Close(); err != nil {
		return runtimef("备份校验", "关闭临时文件: %v", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return runtimef("备份校验", "原子写入 %s: %v", target, err)
	}
	return nil
}
