// 本文件测试备份恢复的安全路径。
package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupRestoreStaged(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	if _, err := a.CreateBackup(context.Background(), archive); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "restore")
	res, err := a.RestoreBackup(context.Background(), archive, out, false, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Count < 3 {
		t.Fatalf("count = %d", res.Count)
	}
	body, err := os.ReadFile(filepath.Join(out, "config", "ss.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "indexFile") {
		t.Fatalf("restored ss.json = %s", body)
	}
	if _, err := os.Stat(filepath.Join(out, "restore-map.json")); err != nil {
		t.Fatal(err)
	}
}

func TestBackupRestoreInPlace(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	if _, err := a.CreateBackup(context.Background(), archive); err != nil {
		t.Fatal(err)
	}
	ssPath := filepath.Join(dir, "ss.json")
	if err := os.WriteFile(ssPath, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := a.RestoreBackup(context.Background(), archive, "", true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Backup == "" {
		t.Fatal("missing pre-restore backup")
	}
	body, err := os.ReadFile(ssPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "indexFile") {
		t.Fatalf("restored ss.json = %s", body)
	}
}
