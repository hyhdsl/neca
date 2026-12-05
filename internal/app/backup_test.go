// 本文件测试完整备份的创建与校验。
package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBackupCreateVerify(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	out := filepath.Join(t.TempDir(), "backup.tar.gz")
	path, err := a.CreateBackup(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if path != out {
		t.Fatalf("path = %s", path)
	}
	n, err := a.VerifyBackup(out)
	if err != nil {
		t.Fatal(err)
	}
	if n < 3 {
		t.Fatalf("files = %d", n)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %o", info.Mode().Perm())
		}
	}
}
