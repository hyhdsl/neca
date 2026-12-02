//go:build linux

// 本文件覆盖更新安装的备份、版本门禁、锁与临时目录隔离。
package update

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func testPackageForInstall(t *testing.T) *Package {
	t.Helper()
	path, _, _ := validPackage(t)
	pkg, err := LoadPackageWithVerifier(path, acceptVerifier{})
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func TestInstallPackageBacksUpAndReplaces(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	libDir := filepath.Join(root, "libexec")
	backupDir := filepath.Join(root, "backups")
	for _, dir := range []string{binDir, libDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	necaPath := filepath.Join(binDir, "neca")
	necatPath := filepath.Join(libDir, "necat")
	if err := os.WriteFile(necaPath, []byte("old-neca"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(necatPath, []byte("old-necat"), 0o755); err != nil {
		t.Fatal(err)
	}
	pkg := testPackageForInstall(t)
	if err := InstallPackage(pkg, InstallOptions{
		NecaPath: necaPath, NecatPath: necatPath, BackupDir: backupDir,
		LockPath: filepath.Join(root, "update.lock"), AllowNonRoot: true, CurrentVersion: "v2.1.0",
	}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(necaPath)
	if err != nil || string(got) != string(pkg.neca) {
		t.Fatalf("neca not replaced: %q err=%v", got, err)
	}
	got, err = os.ReadFile(necatPath)
	if err != nil || string(got) != string(pkg.necat) {
		t.Fatalf("necat not replaced: %q err=%v", got, err)
	}
	backups, err := os.ReadDir(backupDir)
	if err != nil || len(backups) != 2 {
		t.Fatalf("expected two backups, got %d err=%v", len(backups), err)
	}
}

func TestInstallPackageRejectsOlderVersion(t *testing.T) {
	pkg := testPackageForInstall(t)
	root := t.TempDir()
	err := InstallPackage(pkg, InstallOptions{
		NecaPath: filepath.Join(root, "neca"), NecatPath: filepath.Join(root, "necat"),
		BackupDir: filepath.Join(root, "backups"), LockPath: filepath.Join(root, "lock"),
		AllowNonRoot: true, CurrentVersion: "v9.0.0",
	})
	if err == nil || !strings.Contains(err.Error(), "低于当前版本") {
		t.Fatalf("expected version rejection, got %v", err)
	}
}

func TestInstallPackageAllowsExplicitDowngrade(t *testing.T) {
	pkg := testPackageForInstall(t)
	root := t.TempDir()
	err := InstallPackage(pkg, InstallOptions{
		NecaPath: filepath.Join(root, "neca"), NecatPath: filepath.Join(root, "necat"),
		BackupDir: filepath.Join(root, "backups"), LockPath: filepath.Join(root, "lock"),
		AllowNonRoot: true, CurrentVersion: "v9.0.0", AllowDowngrade: true,
	})
	if err != nil {
		t.Fatalf("explicit downgrade should install: %v", err)
	}
}

func TestInstallPackageLockConflict(t *testing.T) {
	pkg := testPackageForInstall(t)
	root := t.TempDir()
	lockPath := filepath.Join(root, "lock")
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	err = InstallPackage(pkg, InstallOptions{
		NecaPath: filepath.Join(root, "neca"), NecatPath: filepath.Join(root, "necat"),
		BackupDir: filepath.Join(root, "backups"), LockPath: lockPath, AllowNonRoot: true,
	})
	if err == nil || !strings.Contains(err.Error(), "另一个更新") {
		t.Fatalf("expected lock conflict, got %v", err)
	}
}
