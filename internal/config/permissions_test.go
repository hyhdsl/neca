// 本文件测试配置文件权限检查。
package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCheckFilePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ss.json")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckFilePermissions(path); err != nil {
		t.Fatalf("0600 file rejected: %v", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	var ce *Error
	if err := CheckFilePermissions(path); !errors.As(err, &ce) || ce.Code != "config.insecure_permissions" {
		t.Fatalf("0644 file accepted: %v", err)
	}
}
