// 本文件测试加密备份的 staging 恢复、目标保护与失败清理。
package core

import (
	"archive/tar"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestoreBackupRoundTrip(t *testing.T) {
	home, fpr := testGPGKey(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pki"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o700); err != nil {
		t.Fatal(err)
	}
	mustWriteTestFile(t, filepath.Join(root, "pki", "ca.key"), "test-ca-key-material")
	mustWriteTestFile(t, filepath.Join(root, "config", "neca.json"), "{\"test\":true}")
	if err := os.Chmod(filepath.Join(root, "config", "neca.json"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("neca.json", filepath.Join(root, "config", "link.json")); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "backup.tar.gz.gpg")
	if _, err := CreateBackup(context.Background(), BackupOptions{
		Root: root, Includes: []string{"pki", "config"}, OutPath: archive,
		GPG: GPGEncryptOptions{Recipients: []string{fpr}, HomeDir: home},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := WriteSHA256Sidecar(archive); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "restored")
	result, err := RestoreBackup(context.Background(), BackupRestoreOptions{ArchivePath: archive, OutPath: out, GPGHome: home})
	if err != nil {
		t.Fatal(err)
	}
	if result.OutPath != out || result.Files != 2 || result.Bytes == 0 || !result.ChecksumVerified {
		t.Fatalf("result = %+v", result)
	}
	if data, err := os.ReadFile(filepath.Join(out, "pki", "ca.key")); err != nil || string(data) != "test-ca-key-material" {
		t.Fatalf("ca.key = %q, err = %v", data, err)
	}
	info, err := os.Stat(filepath.Join(out, "config", "neca.json"))
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("config mode = %v, err = %v", infoMode(info), err)
	}
	linkInfo, err := os.Lstat(filepath.Join(out, "config", "link.json"))
	if err != nil || linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink info = %v, err = %v", linkInfo, err)
	}
	if target, err := os.Readlink(filepath.Join(out, "config", "link.json")); err != nil || target != "neca.json" {
		t.Fatalf("symlink target = %q, err = %v", target, err)
	}
	if _, err := os.Lstat(filepath.Join(out, backupManifestName)); !os.IsNotExist(err) {
		t.Fatalf("manifest should not be restored: %v", err)
	}
}

func TestRestoreBackupRejectsExistingTarget(t *testing.T) {
	home, fpr := testGPGKey(t)
	archive := writeEncryptedTestArchive(t, context.Background(), home, fpr, []testBackupEntry{{name: "pki/ca.key", body: "x"}})
	out := filepath.Join(t.TempDir(), "restored")
	if err := os.Mkdir(out, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(out, "keep")
	mustWriteTestFile(t, sentinel, "keep")
	if _, err := RestoreBackup(context.Background(), BackupRestoreOptions{ArchivePath: archive, OutPath: out, GPGHome: home}); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("error = %v, want existing target rejection", err)
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep" {
		t.Fatalf("sentinel = %q, err = %v", data, err)
	}
}

func TestRestoreBackupFailureLeavesNoTarget(t *testing.T) {
	home, fpr := testGPGKey(t)
	archive := writeEncryptedTestArchive(t, context.Background(), home, fpr, []testBackupEntry{
		{name: "pki/ca.key", body: "x"},
		{name: "../escape", body: "x"},
	})
	parent := t.TempDir()
	out := filepath.Join(parent, "restored")
	if _, err := RestoreBackup(context.Background(), BackupRestoreOptions{ArchivePath: archive, OutPath: out, GPGHome: home}); err == nil {
		t.Fatal("unsafe archive should fail restore")
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		t.Fatalf("target should not exist after failure: %v", err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".restored.restore-") {
			t.Fatalf("staging residue: %s", entry.Name())
		}
	}
}

func TestRestoreBackupRejectsSymlinkEscapeWithoutTarget(t *testing.T) {
	home, fpr := testGPGKey(t)
	archive := writeEncryptedTestArchive(t, context.Background(), home, fpr, []testBackupEntry{
		{name: "pki/ca.key", body: "x"},
		{name: "pki/link", link: "../../outside", typeflag: tar.TypeSymlink},
	})
	out := filepath.Join(t.TempDir(), "restored")
	if _, err := RestoreBackup(context.Background(), BackupRestoreOptions{ArchivePath: archive, OutPath: out, GPGHome: home}); err == nil {
		t.Fatal("symlink escape should fail restore")
	}
	if _, err := os.Lstat(out); !os.IsNotExist(err) {
		t.Fatalf("target should not exist after failure: %v", err)
	}
}
