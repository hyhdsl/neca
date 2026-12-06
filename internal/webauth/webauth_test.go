// 本文件验证 web.db 密码、认证模式与根目录白名单。
package webauth

import (
	"encoding/base64"
	"errors"

	wa "github.com/go-webauthn/webauthn/webauthn"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPasswordAndAuthMode(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SetPassword("admin", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	user, err := store.GetUser()
	if err != nil {
		t.Fatal(err)
	}
	if user.AuthMode != AuthModePassword || len(user.UserHandle) != 32 {
		t.Fatalf("user = %+v", user)
	}
	if _, err := store.VerifyPassword("wrong password"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("wrong password err = %v", err)
	}
	if _, err := store.VerifyPassword("correct horse battery"); err != nil {
		t.Fatalf("valid password err = %v", err)
	}
	if err := store.SetAuthMode(AuthModePasskeyOnly); !errors.Is(err, ErrNoPasskey) {
		t.Fatalf("mode err = %v", err)
	}
	if err := store.SetAuthMode(AuthModePassword); err != nil {
		t.Fatal(err)
	}
}

func TestPasskeyLastProtection(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SetPassword("admin", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	cred := &wa.Credential{ID: []byte("test-credential")}
	if err := AddPasskey(store, cred, "E2E", "localhost"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetAuthMode(AuthModePasswordPasskey); err != nil {
		t.Fatal(err)
	}
	id := base64.RawURLEncoding.EncodeToString(cred.ID)
	if err := store.RemovePasskey(id); !errors.Is(err, ErrLastPasskey) {
		t.Fatalf("last remove err = %v", err)
	}
	if err := store.SetAuthMode(AuthModePassword); err != nil {
		t.Fatal(err)
	}
	if err := store.RemovePasskey(id); err != nil {
		t.Fatal(err)
	}
}
func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPasswordHash("correct horse battery", hash) {
		t.Fatal("hash should verify")
	}
	if VerifyPasswordHash("wrong password", hash) {
		t.Fatal("wrong password verified")
	}
}

func TestRootPathRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rootpath.json")
	cfg := RootPathConfig{SchemaVersion: CurrentSchema}
	if err := cfg.Add(RootPath{ID: "certs", Path: filepath.Join(dir, "certs"), ReadOnly: true}); err != nil {
		t.Fatal(err)
	}
	if err := SaveRootPaths(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := LoadRootPaths(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Roots) != 1 || got.Roots[0].ID != "certs" {
		t.Fatalf("roots = %+v", got.Roots)
	}
	if info, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatalf("mode = %v", info.Mode())
	}
	if !got.Remove("certs") || len(got.Roots) != 0 {
		t.Fatalf("remove failed: %+v", got.Roots)
	}
}
