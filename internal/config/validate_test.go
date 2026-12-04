// 本文件测试平台配置 fixture 的加载与校验。
package config

import (
	"path/filepath"
	"testing"
)

func TestFixtures(t *testing.T) {
	files, err := filepath.Glob("testdata/fixtures/*/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("fixture count = %d, want 3", len(files))
	}
	for _, file := range files {
		if _, err := LoadFile(file); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
}
