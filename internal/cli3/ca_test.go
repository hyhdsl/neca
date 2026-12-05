// 本文件测试顶层 ca verify。
package cli3

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/ca"
)

func TestCAVerifyCLI(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ca")
	if _, err := ca.Create(ca.CreateRequest{Dir: dir, CommonName: "CLI CA", Days: 2, KeyBits: 2048, Yes: true, AllowNonRoot: true}); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := Run([]string{"ca", "verify", "--dir", dir}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "CA\t") {
		t.Fatalf("out=%q", out.String())
	}
}
