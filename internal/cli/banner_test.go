// 本文件测试无参数 banner 的安装状态检测。
package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectInstallState(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	if got := detectInstallState(missing, false); got != installMissing {
		t.Fatalf("missing state = %v, want missing", got)
	}
	file := filepath.Join(dir, "necat")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := detectInstallState(file, false); got != installPresent {
		t.Fatalf("regular file state = %v, want present", got)
	}
	if got := detectInstallState(file, true); got != installMissing {
		t.Fatalf("non-executable state = %v, want missing", got)
	}
	if err := os.Chmod(file, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := detectInstallState(file, true); got != installPresent {
		t.Fatalf("executable state = %v, want present", got)
	}
	if got := detectInstallState(dir, false); got != installMissing {
		t.Fatalf("directory state = %v, want missing", got)
	}
}
