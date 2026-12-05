// 本文件测试 CA 创建与校验。
package ca

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCreateAndVerify(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	res, err := Create(CreateRequest{Dir: dir, CommonName: "Test CA", Days: 2, KeyBits: 2048, Yes: true, AllowNonRoot: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Fingerprint == "" || res.Subject == "" {
		t.Fatalf("result = %+v", res)
	}
	data, err := os.ReadFile(res.Paths.Cert)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(data)
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if !cert.IsCA || cert.KeyUsage&x509.KeyUsageCertSign == 0 {
		t.Fatalf("cert not CA: %+v", cert)
	}
	got, err := Verify(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Fingerprint != res.Fingerprint {
		t.Fatalf("fingerprint = %s", got.Fingerprint)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(res.Paths.Key)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("key mode = %o", info.Mode().Perm())
		}
	}
}

func TestCreateWithPassphrase(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	pass := []byte("correct horse battery staple")
	res, err := Create(CreateRequest{Dir: dir, CommonName: "Encrypted CA", Days: 2, KeyBits: 2048, Yes: true, AllowNonRoot: true, Passphrase: pass})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(res.Paths.Key)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(data)
	if block == nil || !x509.IsEncryptedPEMBlock(block) {
		t.Fatalf("key is not encrypted")
	}
	der, err := x509.DecryptPEMBlock(block, pass)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x509.ParsePKCS8PrivateKey(der); err != nil {
		t.Fatal(err)
	}
	if _, err := x509.DecryptPEMBlock(block, []byte("wrong")); err == nil {
		t.Fatal("wrong passphrase decrypted key")
	}
	if _, err := Verify(dir); err != nil {
		t.Fatal(err)
	}
}

func TestCreateRefusesNonEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(CreateRequest{Dir: dir, CommonName: "CA", Yes: true, AllowNonRoot: true}); err == nil {
		t.Fatal("expected non-empty error")
	}
}

func TestCreateDryRun(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	res, err := Create(CreateRequest{Dir: dir, CommonName: "CA", DryRun: true, AllowNonRoot: true})
	if err != nil || !res.DryRun {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("dry-run created directory")
	}
}
