// 本文件测试 OpenVPN CA 代激活时同步 CRL 元数据。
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
	"path/filepath"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/store"
)

func TestActivateOpenVPNGenerationSyncsCRL(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	caDir := filepath.Join(dir, "op-ca")
	if err := os.MkdirAll(caDir, 0o700); err != nil {
		t.Fatal(err)
	}
	certPath, crlPath := writeTestCAAndCRL(t, caDir)
	gen := store.CAGeneration{
		Platform: "op", Generation: 2, Dir: caDir,
		CertPath: certPath, CRLFile: crlPath,
		Fingerprint: "op-test-ca", Status: CAGenerationPrepared,
		CreatedAt: time.Now().UTC(),
	}
	if err := a.store.SaveCAGeneration(context.Background(), gen); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ActivateCAGeneration(context.Background(), "op", 2, true); err != nil {
		t.Fatal(err)
	}
	crls, err := a.CRLs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(crls) != 1 || crls[0].Path != crlPath {
		t.Fatalf("CRL metadata = %+v, want path %s", crls, crlPath)
	}
}

func writeTestCAAndCRL(t *testing.T, dir string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "OpenVPN Test CA"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "ca.crt")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	crlDER, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
		Number: big.NewInt(1), ThisUpdate: now, NextUpdate: now.Add(time.Hour),
	}, cert, key)
	if err != nil {
		t.Fatal(err)
	}
	crlPath := filepath.Join(dir, "crl.pem")
	if err := os.WriteFile(crlPath, pem.EncodeToMemory(&pem.Block{Type: "X509 CRL", Bytes: crlDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certPath, crlPath
}
