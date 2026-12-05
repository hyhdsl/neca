// 本文件测试审计按龄/总量保留清理。
package audit

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRetentionAge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	l, err := OpenFile(path, 0, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	old := path + ".1"
	if err := os.WriteFile(old, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	l.SetRetention(1, 0)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old rotated file should be removed: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("active audit file must survive: %v", err)
	}
}

func TestRetentionTotalBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	l, err := OpenFile(path, 0, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for i, name := range []string{path + ".1", path + ".2"} {
		if err := os.WriteFile(name, make([]byte, 100), 0o600); err != nil {
			t.Fatal(err)
		}
		mod := time.Now().Add(time.Duration(i-2) * time.Hour)
		if err := os.Chtimes(name, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	l.SetRetention(0, 150)
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Fatalf("oldest rotated file should be removed: %v", err)
	}
	if _, err := os.Stat(path + ".2"); err != nil {
		t.Fatalf("newer rotated file should remain: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("active audit file must survive: %v", err)
	}
}
