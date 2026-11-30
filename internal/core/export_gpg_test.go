// 本文件测试 GPG 公钥加密的 CSV 导出路径与回读。
package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/core/ports"
)

type emptyIndexStore struct{}

func (emptyIndexStore) Load(context.Context) ([]ports.Row, error)              { return nil, nil }
func (emptyIndexStore) Update(context.Context, func(*ports.Index) error) error { return nil }

func TestExportCertsEncrypted(t *testing.T) {
	home, fpr := testGPGKey(t)
	root := t.TempDir()
	cfg := &Config{PKIDir: root, ArchiveDir: root, ExportDir: root}
	oss := NewOpenSSL(NewExecRunner())
	result, err := ExportCertsWithOptions(context.Background(), cfg, emptyIndexStore{}, oss, ExportIssued, "", ExportOptions{
		GPG: GPGEncryptOptions{Recipients: []string{fpr}, HomeDir: home},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Encrypted || result.Count != 0 || !strings.HasSuffix(result.Path, ".csv.gpg") {
		t.Fatalf("result = %+v", result)
	}
	decrypt := exec.Command("gpg", "--batch", "--quiet", "--decrypt", result.Path)
	decrypt.Env = append(os.Environ(), "GNUPGHOME="+home)
	out, err := decrypt.Output()
	if err != nil {
		t.Fatalf("解密导出失败: %v", err)
	}
	if !strings.Contains(string(out), "CN") || !strings.Contains(string(out), "序列号") {
		t.Fatalf("CSV 内容异常: %q", out)
	}
	if _, err := os.Stat(filepath.Join(root, "certs-issued.csv")); err == nil {
		t.Fatal("加密导出不应产生明文 CSV")
	}
}

func TestExportCertsEncryptedRequiresGPGPath(t *testing.T) {
	root := t.TempDir()
	cfg := &Config{PKIDir: root, ArchiveDir: root, ExportDir: root}
	_, err := ExportCertsWithOptions(context.Background(), cfg, emptyIndexStore{}, NewOpenSSL(NewExecRunner()), ExportIssued, filepath.Join(root, "out.csv"), ExportOptions{
		GPG: GPGEncryptOptions{Recipients: []string{"0123456789ABCDEF0123456789ABCDEF01234567"}},
	})
	if err == nil || !strings.Contains(err.Error(), ".gpg") {
		t.Fatalf("error = %v, want .gpg path rejection", err)
	}
}
