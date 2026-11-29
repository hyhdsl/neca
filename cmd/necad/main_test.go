// 本文件测试旧 Web 审计日志的格式迁移保护。

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRotateLegacyWebAudit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "web-audit.log")
	if err := os.WriteFile(path, []byte("2026-01-01 old text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rotateLegacyWebAudit(path); err != nil {
		t.Fatalf("rotate legacy: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("legacy file still at original path: %v", err)
	}
	matches, err := filepath.Glob(path + ".legacy-*")
	if err != nil || len(matches) != 1 {
		t.Fatalf("legacy backup = %v, %v", matches, err)
	}
	if err := os.WriteFile(path, []byte("{\"schema\":1}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rotateLegacyWebAudit(path); err != nil {
		t.Fatalf("rotate jsonl: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("JSONL file should remain: %v", err)
	}
}
