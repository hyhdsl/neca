// 本文件测试 GPG 公钥加密写入器；无 gpg 或无法生成临时密钥时跳过。
package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testGPGKey(t *testing.T) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("gpg"); err != nil {
		t.Skip("gpg not installed")
	}
	home := t.TempDir()
	if err := os.Chmod(home, 0o700); err != nil {
		t.Fatal(err)
	}
	gen := exec.Command("gpg", "--batch", "--quiet", "--pinentry-mode", "loopback", "--passphrase", "",
		"--quick-generate-key", "Neca Test <test@example.invalid>", "default", "default", "0")
	gen.Env = append(os.Environ(), "GNUPGHOME="+home)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("生成测试 GPG 密钥失败: %v: %s", err, out)
	}
	list := exec.Command("gpg", "--batch", "--with-colons", "--list-keys")
	list.Env = append(os.Environ(), "GNUPGHOME="+home)
	out, err := list.Output()
	if err != nil {
		t.Fatalf("列出测试 GPG 密钥失败: %v", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.Split(line, ":")
		if len(parts) > 9 && parts[0] == "fpr" && parts[9] != "" {
			return home, parts[9]
		}
	}
	t.Fatal("未找到测试 GPG 指纹")
	return "", ""
}

func TestNormalizeGPGRecipients(t *testing.T) {
	const fpr = "0123456789ABCDEF0123456789ABCDEF01234567"
	got, err := NormalizeGPGRecipients([]string{" 0x" + strings.ToLower(fpr) + ", " + fpr})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != fpr {
		t.Fatalf("recipients = %v, want deduplicated %s", got, fpr)
	}
	for _, bad := range []string{"", "admin", "1234", "zzzzzzzzzzzzzzzz"} {
		if _, err := NormalizeGPGRecipients([]string{bad}); err == nil {
			t.Fatalf("recipient %q should be rejected", bad)
		}
	}
}

func TestGPGEncryptWriterRoundTrip(t *testing.T) {
	home, fpr := testGPGKey(t)
	out := filepath.Join(t.TempDir(), "data.gpg")
	plain := []byte("neca gpg test payload")
	if err := EncryptBytesWithGPG(context.Background(), GPGEncryptOptions{Recipients: []string{fpr}, HomeDir: home}, out, plain); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(out); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("output mode = %v, err = %v", infoMode(info), err)
	}
	decrypt := exec.Command("gpg", "--batch", "--quiet", "--decrypt", out)
	decrypt.Env = append(os.Environ(), "GNUPGHOME="+home)
	got, err := decrypt.Output()
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if string(got) != string(plain) {
		t.Fatalf("plaintext = %q, want %q", got, plain)
	}
}

func infoMode(info os.FileInfo) os.FileMode {
	if info == nil {
		return 0
	}
	return info.Mode().Perm()
}
