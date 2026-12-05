// 本文件测试配置目录发现与 LoadSet。
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveDir(t *testing.T) {
	t.Setenv("NECA_CONFIG_DIR", "/env/neca")
	if got := ResolveDir("/explicit"); got != "/explicit" {
		t.Fatalf("explicit = %q", got)
	}
	if got := ResolveDir(""); got != "/env/neca" {
		t.Fatalf("env = %q", got)
	}
	t.Setenv("NECA_CONFIG_DIR", "")
	if got := ResolveDir(""); got != DefaultDir {
		t.Fatalf("default = %q", got)
	}
}

func TestLoadSet(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("neca.json", `{"schemaVersion":1,"language":"zh-CN"}`)
	write("ss.json", `{"schemaVersion":1,"platform":"ss","name":"ss","layout":"swanctl","paths":{"caCert":"/tmp/ca.crt"},"instances":[{"id":"i","service":"s"}],"profiles":{"client":{}}}`)
	set, err := LoadSet(dir)
	if err != nil {
		t.Fatal(err)
	}
	if set.Global.Language != "zh-CN" || set.Platforms[PlatformSS] == nil {
		t.Fatalf("unexpected set: %+v", set)
	}
	if set.Platforms[PlatformOP] != nil {
		t.Fatal("op should be missing")
	}
}
