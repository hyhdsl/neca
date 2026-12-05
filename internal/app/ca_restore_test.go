// 本文件测试 CA staged 恢复。
package app

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	capkg "github.com/hyhdsl/neca/internal/ca"
)

func writeCABackup(t *testing.T, archive, caDir string) {
	t.Helper()
	names := map[string]string{
		"caCert": "ca.crt", "caKey": "ca.key", "caConf": "openssl.cnf",
		"indexFile": "index.txt", "serialFile": "serial", "crlNumFile": "crlnumber",
	}
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	entries := []fullBackupEntry{}
	for key, name := range names {
		data, err := os.ReadFile(filepath.Join(caDir, name))
		if err != nil {
			t.Fatal(err)
		}
		entry := "pki/ss/" + key
		if err := addTar(tw, entry, data); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		entries = append(entries, fullBackupEntry{Name: entry, SHA256: hex.EncodeToString(sum[:]), Bytes: len(data)})
	}
	body, err := json.MarshalIndent(fullBackupManifest{Version: backupVersion, Files: entries}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := addTar(tw, "manifest.json", body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreCAStaged(t *testing.T) {
	caDir := filepath.Join(t.TempDir(), "ca")
	if _, err := capkg.Create(capkg.CreateRequest{Dir: caDir, CommonName: "Restore CA", Days: 2, KeyBits: 2048, Yes: true, AllowNonRoot: true}); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "ca.tar.gz")
	writeCABackup(t, archive, caDir)
	a, err := OpenCA(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "restored")
	res, err := a.RestoreCA(context.Background(), archive, "ss", out, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Fingerprint == "" {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(out, "ca.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := capkg.Verify(out); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreCADryRun(t *testing.T) {
	caDir := filepath.Join(t.TempDir(), "ca")
	if _, err := capkg.Create(capkg.CreateRequest{Dir: caDir, CommonName: "Dry CA", Days: 2, KeyBits: 2048, Yes: true, AllowNonRoot: true}); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "ca.tar.gz")
	writeCABackup(t, archive, caDir)
	a, _ := OpenCA(t.TempDir())
	out := filepath.Join(t.TempDir(), "restored")
	res, err := a.RestoreCA(context.Background(), archive, "ss", out, true)
	if err != nil || !res.DryRun {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("dry-run created output")
	}
}
