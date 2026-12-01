// 本文件测试加密备份校验、sha256 边车与归档路径安全。
package core

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVerifyBackupAndChecksum(t *testing.T) {
	home, fpr := testGPGKey(t)
	root := t.TempDir()
	for _, dir := range []string{"pki", "clients/alice", "config", "web-secrets"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	mustWriteTestFile(t, filepath.Join(root, "pki", "ca.key"), "test-ca-key-material")
	mustWriteTestFile(t, filepath.Join(root, "clients", "alice", "alice.p12"), "test-p12")
	mustWriteTestFile(t, filepath.Join(root, "config", "neca.json"), "{}")
	mustWriteTestFile(t, filepath.Join(root, "web-secrets", "session.key"), "test-session")

	out := filepath.Join(t.TempDir(), "backup.tar.gz.gpg")
	if _, err := CreateBackup(context.Background(), BackupOptions{
		Root: root, Includes: []string{"pki", "clients", "config", "web-secrets"}, OutPath: out,
		GPG: GPGEncryptOptions{Recipients: []string{fpr}, HomeDir: home},
		Now: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatal(err)
	}

	result, err := VerifyBackup(context.Background(), BackupVerifyOptions{ArchivePath: out, GPGHome: home})
	if err != nil {
		t.Fatal(err)
	}
	if result.Files != 4 || result.Bytes == 0 || result.ChecksumVerified || result.ChecksumPath != "" {
		t.Fatalf("verify result = %+v", result)
	}
	if result.ManifestCreatedAt != "2026-12-01T00:00:00Z" {
		t.Fatalf("manifest createdAt = %q", result.ManifestCreatedAt)
	}
	if !containsString(result.Includes, "pki") || !containsString(result.Includes, "web-secrets") {
		t.Fatalf("includes = %v", result.Includes)
	}

	sidecar, sum, err := WriteSHA256Sidecar(out)
	if err != nil {
		t.Fatal(err)
	}
	if sidecar != out+".sha256" || len(sum) != 64 {
		t.Fatalf("sidecar = %q sum = %q", sidecar, sum)
	}
	info, err := os.Stat(sidecar)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("sidecar mode = %v, err = %v", infoMode(info), err)
	}
	sidecarData, err := os.ReadFile(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(sidecarData), sum+"  ") || !strings.HasSuffix(string(sidecarData), filepath.Base(out)+"\n") {
		t.Fatalf("sidecar content = %q", sidecarData)
	}
	result, err = VerifyBackup(context.Background(), BackupVerifyOptions{ArchivePath: out, GPGHome: home})
	if err != nil {
		t.Fatal(err)
	}
	if !result.ChecksumVerified || result.ChecksumPath != sidecar {
		t.Fatalf("checksum result = %+v", result)
	}
	if _, _, err := WriteSHA256Sidecar(out); err == nil {
		t.Fatal("sha256 边车不应覆盖已有文件")
	}
}

func TestVerifyBackupRejectsBadChecksumAndTruncation(t *testing.T) {
	home, fpr := testGPGKey(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pki"), 0o700); err != nil {
		t.Fatal(err)
	}
	mustWriteTestFile(t, filepath.Join(root, "pki", "ca.key"), "test-ca-key-material")
	out := filepath.Join(t.TempDir(), "backup.tar.gz.gpg")
	if _, err := CreateBackup(context.Background(), BackupOptions{
		Root: root, Includes: []string{"pki"}, OutPath: out,
		GPG: GPGEncryptOptions{Recipients: []string{fpr}, HomeDir: home},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := WriteSHA256Sidecar(out); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out+".sha256", []byte(strings.Repeat("0", 64)+"  "+filepath.Base(out)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyBackup(context.Background(), BackupVerifyOptions{ArchivePath: out, GPGHome: home}); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("bad checksum error = %v", err)
	}

	truncated := filepath.Join(t.TempDir(), "truncated.tar.gz.gpg")
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(truncated, data[:len(data)-16], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyBackup(context.Background(), BackupVerifyOptions{ArchivePath: truncated, GPGHome: home}); err == nil {
		t.Fatal("截断归档应校验失败")
	}
}

func TestVerifyBackupRejectsWrongKey(t *testing.T) {
	home1, fpr1 := testGPGKey(t)
	home2, _ := testGPGKey(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pki"), 0o700); err != nil {
		t.Fatal(err)
	}
	mustWriteTestFile(t, filepath.Join(root, "pki", "ca.key"), "test-ca-key-material")
	out := filepath.Join(t.TempDir(), "backup.tar.gz.gpg")
	if _, err := CreateBackup(context.Background(), BackupOptions{
		Root: root, Includes: []string{"pki"}, OutPath: out,
		GPG: GPGEncryptOptions{Recipients: []string{fpr1}, HomeDir: home1},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyBackup(context.Background(), BackupVerifyOptions{ArchivePath: out, GPGHome: home2}); err == nil {
		t.Fatal("错误私钥应导致 GPG 解密失败")
	}
}

func TestVerifyBackupRejectsUnsafePaths(t *testing.T) {
	home, fpr := testGPGKey(t)
	ctx := context.Background()
	cases := []struct {
		name    string
		entries []testBackupEntry
		want    string
	}{
		{
			name: "parent traversal",
			entries: []testBackupEntry{
				{name: "pki/ca.key", body: "x"},
				{name: "../escape", body: "x"},
			},
			want: "越界",
		},
		{
			name: "absolute path",
			entries: []testBackupEntry{
				{name: "pki/ca.key", body: "x"},
				{name: "/tmp/escape", body: "x"},
			},
			want: "绝对路径",
		},
		{
			name: "symlink escape",
			entries: []testBackupEntry{
				{name: "pki/ca.key", body: "x"},
				{name: "pki/link", link: "../../outside", typeflag: tar.TypeSymlink},
			},
			want: "越界",
		},
		{
			name: "outside includes",
			entries: []testBackupEntry{
				{name: "pki/ca.key", body: "x"},
				{name: "config/neca.json", body: "{}"},
			},
			want: "includes",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			archive := writeEncryptedTestArchive(t, ctx, home, fpr, tc.entries)
			_, err := VerifyBackup(ctx, BackupVerifyOptions{ArchivePath: archive, GPGHome: home})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestVerifyBackupRejectsMissingManifest(t *testing.T) {
	home, fpr := testGPGKey(t)
	archive := writeEncryptedTestArchive(t, context.Background(), home, fpr, []testBackupEntry{{name: "pki/ca.key", body: "x"}}, false)
	if _, err := VerifyBackup(context.Background(), BackupVerifyOptions{ArchivePath: archive, GPGHome: home}); err == nil || !strings.Contains(err.Error(), "manifest") {
		t.Fatalf("error = %v", err)
	}
}

func TestCreateBackupRejectsEscapingSymlink(t *testing.T) {
	home, fpr := testGPGKey(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pki"), 0o700); err != nil {
		t.Fatal(err)
	}
	mustWriteTestFile(t, filepath.Join(root, "pki", "ca.key"), "test-ca-key-material")
	if err := os.Symlink("../../outside", filepath.Join(root, "pki", "escape")); err != nil {
		t.Fatal(err)
	}
	_, err := CreateBackup(context.Background(), BackupOptions{
		Root: root, Includes: []string{"pki"}, OutPath: filepath.Join(t.TempDir(), "backup.gpg"),
		GPG: GPGEncryptOptions{Recipients: []string{fpr}, HomeDir: home},
	})
	if err == nil || !strings.Contains(err.Error(), "符号链接") {
		t.Fatalf("error = %v, want unsafe symlink rejection", err)
	}
}

type testBackupEntry struct {
	name     string
	body     string
	link     string
	typeflag byte
}

func writeEncryptedTestArchive(t *testing.T, ctx context.Context, home, fpr string, entries []testBackupEntry, withManifest ...bool) string {
	t.Helper()
	includeManifest := true
	if len(withManifest) > 0 {
		includeManifest = withManifest[0]
	}
	var manifestData []byte
	var err error
	if includeManifest {
		manifestData, err = json.Marshal(backupArchiveManifest{
			Format: backupManifestFormat, CreatedAt: time.Now().UTC().Format(time.RFC3339), Includes: []string{"pki"},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	if includeManifest {
		if err := tw.WriteHeader(&tar.Header{Name: backupManifestName, Mode: 0o600, Size: int64(len(manifestData)), ModTime: time.Now(), Format: tar.FormatPAX}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(manifestData); err != nil {
			t.Fatal(err)
		}
	}
	for _, entry := range entries {
		flag := entry.typeflag
		if flag == 0 {
			flag = tar.TypeReg
		}
		header := &tar.Header{Name: entry.name, Mode: 0o600, Typeflag: flag, Linkname: entry.link, ModTime: time.Now(), Format: tar.FormatPAX}
		if flag == tar.TypeReg {
			header.Size = int64(len(entry.body))
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if flag == tar.TypeReg {
			if _, err := tw.Write([]byte(entry.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "unsafe.tar.gz.gpg")
	if err := EncryptBytesWithGPG(ctx, GPGEncryptOptions{Recipients: []string{fpr}, HomeDir: home}, archive, buffer.Bytes()); err != nil {
		t.Fatal(err)
	}
	return archive
}

func mustWriteTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
