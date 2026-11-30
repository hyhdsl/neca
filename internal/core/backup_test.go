// 本文件测试加密备份归档的打包与解密回读。
package core

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateBackupEncryptedRoundTrip(t *testing.T) {
	home, fpr := testGPGKey(t)
	root := t.TempDir()
	for _, dir := range []string{"pki", "clients/alice", "config", "web-secrets"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite := func(rel, content string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, rel), []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("pki/ca.key", "test-ca-key-material", 0o600)
	mustWrite("clients/alice/alice.p12", "test-p12", 0o600)
	mustWrite("config/neca.json", "{}", 0o600)
	mustWrite("web-secrets/session.key", "test-session", 0o600)

	out := filepath.Join(t.TempDir(), "backup.tar.gz.gpg")
	result, err := CreateBackup(context.Background(), BackupOptions{
		Root: root, OutPath: out,
		GPG: GPGEncryptOptions{Recipients: []string{fpr}, HomeDir: home},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Files < 4 || result.Bytes == 0 || result.Path != out {
		t.Fatalf("result = %+v", result)
	}
	if info, err := os.Stat(out); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("output mode = %v, err = %v", infoMode(info), err)
	}
	decrypt := exec.Command("gpg", "--batch", "--quiet", "--decrypt", out)
	decrypt.Env = append(os.Environ(), "GNUPGHOME="+home)
	plain, err := decrypt.Output()
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(plain))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	found := map[string]string{}
	for {
		header, err := tr.Next()
		if err != nil {
			break
		}
		var data bytes.Buffer
		_, _ = data.ReadFrom(tr)
		found[header.Name] = data.String()
	}
	for _, name := range []string{"neca-backup-manifest.json", "pki/ca.key", "clients/alice/alice.p12", "config/neca.json"} {
		if _, ok := found[name]; !ok {
			t.Fatalf("备份缺少 %s；实际=%v", name, found)
		}
	}
	if strings.Contains(found["neca-backup-manifest.json"], root) {
		t.Fatal("manifest 不应包含绝对根路径")
	}
	if found["pki/ca.key"] != "test-ca-key-material" {
		t.Fatalf("ca.key content = %q", found["pki/ca.key"])
	}
}

func TestCreateBackupDefaultRequiresCAKey(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pki"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := CreateBackup(context.Background(), BackupOptions{
		Root: root, OutPath: filepath.Join(t.TempDir(), "backup.gpg"),
		GPG: GPGEncryptOptions{Recipients: []string{"0123456789ABCDEF0123456789ABCDEF01234567"}},
	})
	if err == nil || !strings.Contains(err.Error(), "ca.key") {
		t.Fatalf("error = %v, want missing ca.key rejection", err)
	}
}

func TestCreateBackupRejectsOutputInsideRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "pki"), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := CreateBackup(context.Background(), BackupOptions{
		Root: root, OutPath: filepath.Join(root, "backup.gpg"),
		GPG: GPGEncryptOptions{Recipients: []string{"0123456789ABCDEF0123456789ABCDEF01234567"}},
	})
	if err == nil || !strings.Contains(err.Error(), "根目录内") {
		t.Fatalf("error = %v, want output-inside-root rejection", err)
	}
}
