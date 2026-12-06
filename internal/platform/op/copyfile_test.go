// 本文件回归测试 CRL 源/目标同路径时不能被截断。
package op

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyFileSamePathDoesNotTruncate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "crl.pem")
	if err := os.WriteFile(path, []byte("CRL"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(path, path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "CRL" {
		t.Fatalf("crl was truncated: %q", string(data))
	}
}
