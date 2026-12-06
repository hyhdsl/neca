// 本文件测试外部 cert/key 与 p12 导入。
package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/platform"
)

func writeExternalCertKey(t *testing.T, dir, cn string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(4242),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, cn+".crt")
	keyPath := filepath.Join(dir, cn+".key")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath
}

func TestImportRejectsNonStrongSwan(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	for _, platform := range []config.Platform{config.PlatformOP, config.PlatformWG} {
		a.set.Platforms[platform] = &config.Config{Platform: platform}
		if _, err := a.Import(context.Background(), string(platform), ImportRequest{}); err == nil {
			t.Fatalf("expected %s import rejection", platform)
		}
	}
}

func TestImportCertKey(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	certPath, keyPath := writeExternalCertKey(t, t.TempDir(), "external")
	res, err := a.Import(context.Background(), "ss", ImportRequest{CertFile: certPath, KeyFile: keyPath})
	if err != nil {
		t.Fatal(err)
	}
	if res.Credential.Name != "external" || res.Credential.Serial != "1092" {
		t.Fatalf("credential = %+v", res.Credential)
	}
	creds, err := a.List(context.Background(), "ss")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range creds {
		if c.Name == "external" {
			found = true
		}
	}
	if !found {
		t.Fatalf("imported credential missing from list: %+v", creds)
	}
	if _, err := a.Import(context.Background(), "ss", ImportRequest{CertFile: certPath, KeyFile: keyPath}); err == nil {
		t.Fatal("expected name conflict")
	}
	if err := a.Revoke(context.Background(), "ss", platform.CredentialRef{Name: "external"}, ""); err == nil {
		t.Fatal("expected imported revoke rejection")
	}
}

func TestImportDryRun(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	certPath, keyPath := writeExternalCertKey(t, t.TempDir(), "dry")
	res, err := a.Import(context.Background(), "ss", ImportRequest{CertFile: certPath, KeyFile: keyPath, DryRun: true})
	if err != nil || !res.DryRun {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if _, err := a.store.FindCredentialByName(context.Background(), "ss", "dry"); err == nil {
		t.Fatal("dry-run should not persist")
	}
}

func TestImportP12(t *testing.T) {
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl not installed")
	}
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	tmp := t.TempDir()
	certPath, keyPath := writeExternalCertKey(t, tmp, "p12user")
	p12Path := filepath.Join(tmp, "user.p12")
	passPath := filepath.Join(tmp, "pass.txt")
	if err := os.WriteFile(passPath, []byte("testpass"+string(rune(10))), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("openssl", "pkcs12", "-export", "-in", certPath, "-inkey", keyPath, "-out", p12Path, "-passout", "file:"+passPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("openssl p12: %v %s", err, out)
	}
	res, err := a.Import(context.Background(), "ss", ImportRequest{P12File: p12Path, PasswordFile: passPath})
	if err != nil {
		t.Fatal(err)
	}
	if res.Credential.Name != "p12user" || res.Credential.Profile != "imported" {
		t.Fatalf("credential = %+v", res.Credential)
	}
	if _, ok := res.Files["p12"]; !ok {
		t.Fatalf("files = %+v", res.Files)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(passPath)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("password file mode = %o", info.Mode().Perm())
		}
	}
}
