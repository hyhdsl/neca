// 本文件测试 backup restore CLI。
package cli3

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupRestoreCLI(t *testing.T) {
	dir := setup(t)
	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	var out, errOut bytes.Buffer
	if code := Run([]string{"--config-dir", dir, "backup", "create", "--out", archive}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("create: %d %q", code, errOut.String())
	}
	if err := os.WriteFile(filepath.Join(dir, "ss.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	restoreDir := filepath.Join(t.TempDir(), "staged")
	var rOut, rErr bytes.Buffer
	if code := Run([]string{"--config-dir", dir, "backup", "restore", "--file", archive, "--out", restoreDir}, strings.NewReader(""), &rOut, &rErr); code != 0 {
		t.Fatalf("restore: %d %q", code, rErr.String())
	}
	if !strings.Contains(rOut.String(), "RESTORE") {
		t.Fatalf("out = %q", rOut.String())
	}
	body, err := os.ReadFile(filepath.Join(restoreDir, "config", "ss.json"))
	if err != nil || !strings.Contains(string(body), "indexFile") {
		t.Fatalf("restored ss.json = %s, err=%v", body, err)
	}
}
