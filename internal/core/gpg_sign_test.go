// 本文件测试 GPG 分离签名、原子输出与指纹自校验。
package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeGPGSigner(t *testing.T) {
	const fpr = "0123456789ABCDEF0123456789ABCDEF01234567"
	got, err := NormalizeGPGSigner(" 0x" + strings.ToLower(fpr) + " ")
	if err != nil {
		t.Fatal(err)
	}
	if got != fpr {
		t.Fatalf("signer = %s, want %s", got, fpr)
	}
	for _, bad := range []string{"", "admin", "1234", "zzzzzzzzzzzzzzzz"} {
		if _, err := NormalizeGPGSigner(bad); err == nil {
			t.Fatalf("signer %q should be rejected", bad)
		}
	}
}

func TestSignFileDetachedRoundTrip(t *testing.T) {
	home, fpr := testGPGKey(t)
	path := filepath.Join(t.TempDir(), "client.zip")
	if err := os.WriteFile(path, []byte("test client package"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path + ".asc"); !os.IsNotExist(err) {
		t.Fatalf("signature should not exist yet: %v", err)
	}
	sig, err := SignFileDetached(context.Background(), path, GPGSignOptions{Signer: fpr, HomeDir: home})
	if err != nil {
		t.Fatal(err)
	}
	if sig.Path != path+".asc" || sig.SignerFingerprint != fpr || sig.SHA256 == "" {
		t.Fatalf("signature = %+v", sig)
	}
	info, err := os.Stat(sig.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("signature mode = %v, err = %v", infoMode(info), err)
	}
	verify := exec.Command("gpg", "--batch", "--quiet", "--verify", sig.Path, path)
	verify.Env = append(os.Environ(), "GNUPGHOME="+home)
	if out, err := verify.CombinedOutput(); err != nil {
		t.Fatalf("verify failed: %v: %s", err, out)
	}
	shortPath := filepath.Join(t.TempDir(), "short.zip")
	if err := os.WriteFile(shortPath, []byte("short key id"), 0o600); err != nil {
		t.Fatal(err)
	}
	shortID := fpr[len(fpr)-16:]
	if _, err := SignFileDetached(context.Background(), shortPath, GPGSignOptions{Signer: shortID, HomeDir: home}); err != nil {
		t.Fatalf("short key id should self-verify: %v", err)
	}
}

func TestSignFileDetachedRejectsExistingOutput(t *testing.T) {
	home, fpr := testGPGKey(t)
	path := filepath.Join(t.TempDir(), "client.zip")
	if err := os.WriteFile(path, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".asc", []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := SignFileDetached(context.Background(), path, GPGSignOptions{Signer: fpr, HomeDir: home}); err == nil {
		t.Fatal("existing signature should be rejected")
	}
	if data, err := os.ReadFile(path + ".asc"); err != nil || string(data) != "keep" {
		t.Fatalf("existing signature changed: %q, err = %v", data, err)
	}
}

func TestSignFileDetachedRejectsWrongSigner(t *testing.T) {
	home, _ := testGPGKey(t)
	path := filepath.Join(t.TempDir(), "client.zip")
	if err := os.WriteFile(path, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	const wrong = "0123456789ABCDEF0123456789ABCDEF01234567"
	if _, err := SignFileDetached(context.Background(), path, GPGSignOptions{Signer: wrong, HomeDir: home}); err == nil {
		t.Fatal("missing signing key should fail")
	}
	if _, err := os.Lstat(path + ".asc"); !os.IsNotExist(err) {
		t.Fatalf("signature should not exist after failure: %v", err)
	}
}

func TestSignFileDetachedRejectsSymlink(t *testing.T) {
	home, fpr := testGPGKey(t)
	dir := t.TempDir()
	realPath := filepath.Join(dir, "client.zip")
	if err := os.WriteFile(realPath, []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.zip")
	if err := os.Symlink(realPath, link); err != nil {
		t.Fatal(err)
	}
	if _, err := SignFileDetached(context.Background(), link, GPGSignOptions{Signer: fpr, HomeDir: home}); err == nil {
		t.Fatal("symlink input should be rejected")
	}
}
