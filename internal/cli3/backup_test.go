// 本文件测试 backup 顶层命令。
package cli3

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupCommands(t *testing.T) {
	dir := setup(t)
	out := filepath.Join(t.TempDir(), "backup.tar.gz")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--config-dir", dir, "backup", "create", "--out", out}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("create: code=%d err=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "BACKUP") {
		t.Fatalf("create out = %q", stdout.String())
	}
	var vout, verr bytes.Buffer
	if code := Run([]string{"--config-dir", dir, "backup", "verify", "--file", out}, strings.NewReader(""), &vout, &verr); code != 0 {
		t.Fatalf("verify: code=%d err=%q", code, verr.String())
	}
	if !strings.Contains(vout.String(), "VERIFY") {
		t.Fatalf("verify out = %q", vout.String())
	}
}
