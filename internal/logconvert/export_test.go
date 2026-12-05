// 本文件测试审计日志导出。
package logconvert

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExportAtomicAndOverwrite(t *testing.T) {
	out := filepath.Join(t.TempDir(), "audit.log")
	input := `{"ts":"2026-12-05T18:00:00Z","event":"cert.issue","outcome":"success"}` + "\n"
	var errOut bytes.Buffer
	stats, err := Export(strings.NewReader(input), out, &errOut, Options{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Events != 1 {
		t.Fatalf("stats = %+v", stats)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "[INFO] cert.issue") {
		t.Fatalf("content = %q", data)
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
	if _, err := Export(strings.NewReader(input), out, &errOut, Options{}, false); !errors.Is(err, ErrOutputExists) {
		t.Fatalf("existing output error = %v", err)
	}
	if _, err := Export(strings.NewReader(input), out, &errOut, Options{}, true); err != nil {
		t.Fatalf("force: %v", err)
	}
}
