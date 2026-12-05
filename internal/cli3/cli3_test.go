// 本文件测试 v3 CLI 的一次性命令。
package cli3

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func jesc(s string) string { return strings.ReplaceAll(s, "\\", "\\\\") }

func setup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	index := filepath.Join(dir, "index.txt")
	write("index.txt", "V\t300102120000Z\t\t01\tunknown\t/CN=alice\n")
	write("neca.json", fmt.Sprintf(
		`{"schemaVersion":1,"storePath":"%s","audit":{"file":"%s"}}`,
		jesc(filepath.Join(dir, "neca.db")), jesc(filepath.Join(dir, "audit.jsonl"))))
	write("ss.json", fmt.Sprintf(
		`{"schemaVersion":1,"platform":"ss","name":"ss","layout":"swanctl","paths":{"indexFile":"%s"},"instances":[{"id":"ikev2","service":"strongswan"}],"profiles":{"client":{}}}`,
		jesc(index)))
	return dir
}

func TestList(t *testing.T) {
	dir := setup(t)
	var out, errOut bytes.Buffer
	if code := Run([]string{"--config-dir", dir, "ss", "list"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("code = %d, stderr = %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "alice") {
		t.Fatalf("output = %q", out.String())
	}
	var jsonOut, jsonErr bytes.Buffer
	if code := Run([]string{"--config-dir", dir, "ss", "list", "--json"}, strings.NewReader(""), &jsonOut, &jsonErr); code != 0 {
		t.Fatalf("json code = %d, stderr = %q", code, jsonErr.String())
	}
	var envelope map[string]any
	if err := json.Unmarshal(jsonOut.Bytes(), &envelope); err != nil {
		t.Fatalf("json: %v", err)
	}
	if envelope["ok"] != true {
		t.Fatalf("json envelope = %+v", envelope)
	}
}

func TestUnknownPlatform(t *testing.T) {
	dir := setup(t)
	var out, errOut bytes.Buffer
	if code := Run([]string{"--config-dir", dir, "op", "list"}, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatalf("code = %d", code)
	}
}
