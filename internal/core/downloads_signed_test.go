// 本文件测试带 GPG 分离签名的客户端下载 zip。
package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func signedDownloadTestConfig(root string) *Config {
	return &Config{
		ClientsDir:       filepath.Join(root, "clients"),
		MetaDir:          filepath.Join(root, "meta"),
		DownloadsDir:     filepath.Join(root, "downloads"),
		DownloadTTL:      time.Minute,
		DownloadMaxFiles: 2,
		P12Profile:       P12Compat,
	}
}

func TestCreateDownloadZipSigned(t *testing.T) {
	home, fpr := testGPGKey(t)
	root := t.TempDir()
	cfg := signedDownloadTestConfig(root)
	cn := "TMP01"
	if err := os.MkdirAll(filepath.Join(cfg.ClientsDir, cn, "Windows"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{cn + ".p12", cn + ".p12.pass", "ca.crt"} {
		if err := os.WriteFile(filepath.Join(cfg.ClientsDir, cn, name), []byte("test"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entry, err := CreateDownloadZipSigned(context.Background(), cfg, cn, []string{PlatformWindows}, &GPGSignOptions{Signer: fpr, HomeDir: home})
	if err != nil {
		t.Fatal(err)
	}
	if entry.SignaturePath != entry.Path+".asc" || entry.SignerFingerprint != fpr || entry.SignatureSHA256 == "" {
		t.Fatalf("entry signature fields = %+v", entry)
	}
	if _, err := os.Stat(entry.SignaturePath); err != nil {
		t.Fatalf("signature missing: %v", err)
	}
	meta, err := os.ReadFile(entry.Path + ".json")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"signaturePath", "signerFingerprint", "signatureSha256"} {
		if !strings.Contains(string(meta), want) {
			t.Fatalf("sidecar missing %s: %s", want, meta)
		}
	}
	verify := exec.Command("gpg", "--batch", "--quiet", "--verify", entry.SignaturePath, entry.Path)
	verify.Env = append(os.Environ(), "GNUPGHOME="+home)
	if out, err := verify.CombinedOutput(); err != nil {
		t.Fatalf("verify failed: %v: %s", err, out)
	}
	removed, err := CleanDownloads(cfg, true)
	if err != nil || removed != 1 {
		t.Fatalf("clean removed=%d err=%v", removed, err)
	}
	for _, path := range []string{entry.Path, entry.SignaturePath, entry.Path + ".json"} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("file should be cleaned: %s (%v)", path, err)
		}
	}
}

func TestCreateDownloadZipSignedFailureLeavesNoZip(t *testing.T) {
	home, _ := testGPGKey(t)
	root := t.TempDir()
	cfg := signedDownloadTestConfig(root)
	cn := "TMP02"
	if err := os.MkdirAll(filepath.Join(cfg.ClientsDir, cn), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{cn + ".p12", cn + ".p12.pass", "ca.crt"} {
		if err := os.WriteFile(filepath.Join(cfg.ClientsDir, cn, name), []byte("test"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const wrong = "0123456789ABCDEF0123456789ABCDEF01234567"
	if _, err := CreateDownloadZipSigned(context.Background(), cfg, cn, []string{PlatformWindows}, &GPGSignOptions{Signer: wrong, HomeDir: home}); err == nil {
		t.Fatal("missing signing key should fail")
	}
	entries, err := os.ReadDir(cfg.DownloadsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".zip") || strings.HasSuffix(entry.Name(), ".json") || strings.HasSuffix(entry.Name(), ".asc") {
			t.Fatalf("signed zip failure left residue: %s", entry.Name())
		}
	}
}
