//go:build linux

// 本文件把已验证的 neca/necat 原子安装到宿主机，并在失败时回滚。
package update

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	DefaultNecaPath  = "/usr/local/bin/neca"
	DefaultNecatPath = "/usr/local/libexec/neca/necat"
	DefaultLockPath  = "/run/neca-update.lock"
)

// InstallOptions 控制系统路径、测试隔离和版本门禁。
type InstallOptions struct {
	NecaPath       string
	NecatPath      string
	BackupDir      string
	LockPath       string
	CurrentVersion string
	AllowNonRoot   bool
	// AllowDowngrade permits a package older than CurrentVersion; callers must
	// only set it after an explicit rollback confirmation.
	AllowDowngrade bool
	Progress       func(string)
}

// InstallPackage 安装已验证的更新包；任何失败都会尝试恢复旧二进制。
func InstallPackage(pkg *Package, opts InstallOptions) error {
	if pkg == nil {
		return errors.New("更新包为空")
	}
	if opts.NecaPath == "" {
		opts.NecaPath = DefaultNecaPath
	}
	if opts.NecatPath == "" {
		opts.NecatPath = DefaultNecatPath
	}
	if opts.BackupDir == "" {
		opts.BackupDir = filepath.Join(filepath.Dir(opts.NecatPath), "backups")
	}
	if opts.LockPath == "" {
		opts.LockPath = DefaultLockPath
	}
	if !opts.AllowNonRoot && os.Geteuid() != 0 {
		return errors.New("更新需要 root 权限")
	}
	if opts.CurrentVersion != "" && !opts.AllowDowngrade && compareVersions(pkg.Info.Version, opts.CurrentVersion) < 0 {
		return fmt.Errorf("更新包版本 %s 低于当前版本 %s", pkg.Info.Version, opts.CurrentVersion)
	}
	if err := validateDestination(opts.NecaPath, opts.AllowNonRoot); err != nil {
		return fmt.Errorf("neca 安装路径不安全: %w", err)
	}
	if err := validateDestination(opts.NecatPath, opts.AllowNonRoot); err != nil {
		return fmt.Errorf("necat 安装路径不安全: %w", err)
	}
	if err := os.MkdirAll(opts.BackupDir, 0o700); err != nil {
		return fmt.Errorf("创建备份目录: %w", err)
	}
	if err := secureDir(opts.BackupDir, opts.AllowNonRoot, true); err != nil {
		return fmt.Errorf("备份目录不安全: %w", err)
	}
	lock, err := acquireLock(opts.LockPath)
	if err != nil {
		return err
	}
	defer releaseLock(lock)
	progress(opts.Progress, "写入临时文件")
	necaTemp, err := writeTemp(opts.NecaPath, pkg.neca)
	if err != nil {
		return err
	}
	necatTemp, err := writeTemp(opts.NecatPath, pkg.necat)
	if err != nil {
		_ = os.Remove(necaTemp)
		return err
	}
	cleanup := func() {
		_ = os.Remove(necaTemp)
		_ = os.Remove(necatTemp)
	}
	progress(opts.Progress, "备份当前版本")
	necaBackup, err := backupFile(opts.NecaPath, opts.BackupDir)
	if err != nil {
		cleanup()
		return fmt.Errorf("备份 neca: %w", err)
	}
	if _, err := backupFile(opts.NecatPath, opts.BackupDir); err != nil {
		cleanup()
		return fmt.Errorf("备份 necat: %w", err)
	}
	progress(opts.Progress, "安装 neca/necat")
	if err := os.Rename(necaTemp, opts.NecaPath); err != nil {
		cleanup()
		return fmt.Errorf("替换 neca: %w", err)
	}
	if err := os.Rename(necatTemp, opts.NecatPath); err != nil {
		rollbackErr := restoreFile(opts.NecaPath, necaBackup, opts.AllowNonRoot)
		if rollbackErr != nil {
			return fmt.Errorf("替换 necat 失败: %v；回滚 neca 也失败: %v", err, rollbackErr)
		}
		return fmt.Errorf("替换 necat 失败，已回滚 neca: %w", err)
	}
	progress(opts.Progress, "安装完成")
	return nil
}

func progress(fn func(string), stage string) {
	if fn != nil {
		fn(stage)
	}
}

func validateDestination(path string, allowNonRoot bool) error {
	if path == "" || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return errors.New("不是规范绝对路径")
	}
	parent := filepath.Dir(path)
	if err := secureDir(parent, allowNonRoot, false); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return errors.New("目标不是普通文件")
	}
	return nil
}

func secureDir(path string, allowNonRoot, create bool) error {
	if create {
		if err := os.MkdirAll(path, 0o700); err != nil {
			return err
		}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("不是普通目录")
	}
	if allowNonRoot {
		return nil
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 {
		return errors.New("目录不属于 root")
	}
	if info.Mode().Perm()&0o022 != 0 {
		return errors.New("目录可被 group/other 写入")
	}
	return nil
}

func acquireLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开更新锁: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, errors.New("另一个更新正在进行")
	}
	return f, nil
}

func releaseLock(f *os.File) {
	if f == nil {
		return
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	_ = f.Close()
}

func randomSuffix() string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	return hex.EncodeToString(raw[:])
}

func writeTemp(path string, data []byte) (string, error) {
	temp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".new-"+randomSuffix())
	f, err := os.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("创建临时文件: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(temp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return "", fmt.Errorf("写入临时文件: %w", err)
	}
	if err := f.Chmod(0o755); err != nil {
		return "", fmt.Errorf("设置临时文件权限: %w", err)
	}
	if os.Geteuid() == 0 {
		if err := f.Chown(0, 0); err != nil {
			return "", fmt.Errorf("设置临时文件所有者: %w", err)
		}
	}
	if err := f.Sync(); err != nil {
		return "", fmt.Errorf("同步临时文件: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("关闭临时文件: %w", err)
	}
	ok = true
	return temp, nil
}

func backupFile(path, backupDir string) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", errors.New("目标不是普通文件")
	}
	src, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer src.Close()
	backup := filepath.Join(backupDir, filepath.Base(path)+"."+time.Now().UTC().Format("20060102T150405")+"."+randomSuffix())
	dst, err := os.OpenFile(backup, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(backup)
		return "", err
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		_ = os.Remove(backup)
		return "", err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(backup)
		return "", err
	}
	return backup, nil
}

func restoreFile(path, backup string, allowNonRoot bool) error {
	if backup == "" {
		return os.Remove(path)
	}
	data, err := os.ReadFile(backup)
	if err != nil {
		return err
	}
	temp, err := writeTemp(path, data)
	if err != nil {
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

// CompareVersions 比较整洁的 vX.Y.Z[-pre]；无法解析时返回 0，避免误拦开发版本。
func CompareVersions(a, b string) int {
	return compareVersions(a, b)
}

// VersionsComparable 报告两个版本是否都能按本项目语义解析。
func VersionsComparable(a, b string) bool {
	_, oka := parseVersion(a)
	_, okb := parseVersion(b)
	return oka && okb
}

// compareVersions 比较整洁的 vX.Y.Z[-pre]；无法解析时返回 0，避免误拦开发版本。
func compareVersions(a, b string) int {
	pa, oka := parseVersion(a)
	pb, okb := parseVersion(b)
	if !oka || !okb {
		return 0
	}
	for i := 0; i < 3; i++ {
		if pa.nums[i] < pb.nums[i] {
			return -1
		}
		if pa.nums[i] > pb.nums[i] {
			return 1
		}
	}
	if pa.pre == pb.pre {
		return 0
	}
	if pa.pre == "" {
		return 1
	}
	if pb.pre == "" {
		return -1
	}
	if pa.pre < pb.pre {
		return -1
	}
	return 1
}

type parsedVersion struct {
	nums [3]int
	pre  string
}

func parseVersion(raw string) (parsedVersion, bool) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "v")
	main, pre, _ := strings.Cut(raw, "-")
	parts := strings.Split(main, ".")
	if len(parts) != 3 {
		return parsedVersion{}, false
	}
	var out parsedVersion
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return parsedVersion{}, false
		}
		out.nums[i] = n
	}
	out.pre = pre
	return out, true
}
