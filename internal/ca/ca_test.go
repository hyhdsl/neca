// 本文件测试 CA 采用与校验。
package ca

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func writeCA(t *testing.T, isCA bool, keyMode os.FileMode) Paths {
	t.Helper()
	dir := t.TempDir()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  isCA,
		BasicConstraintsValid: true,
	}
	if isCA {
		tmpl.KeyUsage = x509.KeyUsageCertSign | x509.KeyUsageCRLSign
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	paths := Paths{
		Cert: filepath.Join(dir, "ca.crt"), Key: filepath.Join(dir, "ca.key"),
		Index: filepath.Join(dir, "index.txt"), Serial: filepath.Join(dir, "serial"),
		CRLNumber: filepath.Join(dir, "crlnumber"), Config: filepath.Join(dir, "openssl.cnf"),
	}
	write := func(path string, data []byte, mode os.FileMode) {
		if err := os.WriteFile(path, data, mode); err != nil {
			t.Fatal(err)
		}
	}
	write(paths.Cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
	write(paths.Key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), keyMode)
	write(paths.Index, []byte{}, 0o644)
	write(paths.Serial, []byte("01\n"), 0o644)
	write(paths.CRLNumber, []byte("01\n"), 0o644)
	write(paths.Config, []byte("[ ca ]\n"), 0o644)
	return paths
}

func TestAdopt(t *testing.T) {
	got, err := Adopt(writeCA(t, true, 0o600))
	if err != nil {
		t.Fatal(err)
	}
	if got.Fingerprint == "" || got.Subject == "" || got.NotAfter.IsZero() {
		t.Fatalf("unexpected CA: %+v", got)
	}
}

func TestAdoptMissing(t *testing.T) {
	paths := writeCA(t, true, 0o600)
	if err := os.Remove(paths.Index); err != nil {
		t.Fatal(err)
	}
	_, err := Adopt(paths)
	var ce *Error
	if !errors.As(err, &ce) || ce.Code != "ca.missing_file" {
		t.Fatalf("err = %v", err)
	}
}

func TestAdoptNotCA(t *testing.T) {
	_, err := Adopt(writeCA(t, false, 0o600))
	var ce *Error
	if !errors.As(err, &ce) || ce.Code != "ca.not_ca" {
		t.Fatalf("err = %v", err)
	}
}

func TestAdoptKeyPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not enforced on Windows")
	}
	_, err := Adopt(writeCA(t, true, 0o644))
	var ce *Error
	if !errors.As(err, &ce) || ce.Code != "ca.insecure_key_permissions" {
		t.Fatalf("err = %v", err)
	}
}

func TestAdoptInvalidCert(t *testing.T) {
	paths := writeCA(t, true, 0o600)
	if err := os.WriteFile(paths.Cert, []byte("not pem"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Adopt(paths)
	var ce *Error
	if !errors.As(err, &ce) || ce.Code != "ca.invalid_cert" {
		t.Fatalf("err = %v", err)
	}
}
