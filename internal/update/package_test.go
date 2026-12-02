//go:build linux

// 本文件覆盖更新包 manifest、签名、哈希和归档边界校验。
package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type acceptVerifier struct{}

func (acceptVerifier) Verify([]byte, []byte) error { return nil }

type rejectVerifier struct{}

func (rejectVerifier) Verify([]byte, []byte) error { return os.ErrPermission }

type testEntry struct {
	name string
	data []byte
	mode byte
	link string
}

func writeTestPackage(t *testing.T, entries []testEntry) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		mode := entry.mode
		if mode == 0 {
			mode = tar.TypeReg
		}
		hdr := &tar.Header{Name: entry.name, Mode: 0o644, Size: int64(len(entry.data)), Typeflag: mode, Linkname: entry.link}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "update.tar.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func validManifest(neca, necat []byte) Manifest {
	sum := func(data []byte) string {
		h := sha256.Sum256(data)
		return hex.EncodeToString(h[:])
	}
	return Manifest{Schema: 1, Version: "v2.2.0", OS: "linux", Arch: "amd64", Files: map[string]string{
		"neca": sum(neca), "necat": sum(necat),
	}}
}

func validPackage(t *testing.T) (string, []byte, []byte) {
	t.Helper()
	neca := []byte("new-neca")
	necat := []byte("new-necat")
	m := validManifest(neca, necat)
	m.Arch = runtimeArchForTest()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return writeTestPackage(t, []testEntry{
		{name: "manifest.json", data: raw},
		{name: "manifest.json.asc", data: []byte("signature")},
		{name: "neca", data: neca},
		{name: "necat", data: necat},
	}), neca, necat
}

func runtimeArchForTest() string {
	return runtime.GOARCH
}

func TestLoadPackage(t *testing.T) {
	path, neca, necat := validPackage(t)
	pkg, err := LoadPackageWithVerifier(path, acceptVerifier{})
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Info.Version != "v2.2.0" || pkg.Info.Arch != runtimeArchForTest() {
		t.Fatalf("unexpected info: %+v", pkg.Info)
	}
	if !bytes.Equal(pkg.neca, neca) || !bytes.Equal(pkg.necat, necat) {
		t.Fatal("package bytes changed")
	}
}

func TestLoadPackageRejectsSignature(t *testing.T) {
	path, _, _ := validPackage(t)
	if _, err := LoadPackageWithVerifier(path, rejectVerifier{}); err == nil {
		t.Fatal("expected signature rejection")
	}
}

func TestLoadPackageRejectsHashMismatch(t *testing.T) {
	neca := []byte("new-neca")
	necat := []byte("new-necat")
	m := validManifest(neca, necat)
	m.Arch = runtimeArchForTest()
	m.Files["neca"] = strings.Repeat("0", 64)
	raw, _ := json.Marshal(m)
	path := writeTestPackage(t, []testEntry{
		{name: "manifest.json", data: raw},
		{name: "manifest.json.asc", data: []byte("signature")},
		{name: "neca", data: neca},
		{name: "necat", data: necat},
	})
	if _, err := LoadPackageWithVerifier(path, acceptVerifier{}); err == nil {
		t.Fatal("expected hash mismatch")
	}
}

func TestLoadPackageRejectsUnknownAndTraversal(t *testing.T) {
	for _, name := range []string{"../evil", "extra"} {
		neca := []byte("neca")
		necat := []byte("necat")
		m := validManifest(neca, necat)
		m.Arch = runtimeArchForTest()
		raw, _ := json.Marshal(m)
		path := writeTestPackage(t, []testEntry{
			{name: "manifest.json", data: raw},
			{name: "manifest.json.asc", data: []byte("signature")},
			{name: "neca", data: neca},
			{name: "necat", data: necat},
			{name: name, data: []byte("bad")},
		})
		if _, err := LoadPackageWithVerifier(path, acceptVerifier{}); err == nil {
			t.Fatalf("expected rejection for %s", name)
		}
	}
}

func TestLoadPackageRejectsSymlink(t *testing.T) {
	neca := []byte("neca")
	necat := []byte("necat")
	m := validManifest(neca, necat)
	m.Arch = runtimeArchForTest()
	raw, _ := json.Marshal(m)
	path := writeTestPackage(t, []testEntry{
		{name: "manifest.json", data: raw},
		{name: "manifest.json.asc", data: []byte("signature")},
		{name: "neca", data: neca},
		{name: "necat", data: necat},
		{name: "evil-link", data: nil, mode: tar.TypeSymlink, link: "/etc/passwd"},
	})
	if _, err := LoadPackageWithVerifier(path, acceptVerifier{}); err == nil {
		t.Fatal("expected symlink rejection")
	}
}
