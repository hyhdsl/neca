// 本文件测试英文模式下的核心错误。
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

func TestEnglishCoreError(t *testing.T) {
	dir := setup(t)
	// 删除 ss.json 中的 CA 路径，使 ca status 在核心层失败。
	body := fmt.Sprintf(`{"schemaVersion":1,"platform":"ss","name":"ss","layout":"swanctl","paths":{"indexFile":"%s"},"instances":[{"id":"ikev2","service":"strongswan"}],"profiles":{"client":{}}}`, jesc(dir+"/index.txt"))
	if err := os.WriteFile(dir+"/ss.json", []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := Run([]string{"--lang", "en-US", "--config-dir", dir, "ss", "ca", "status"}, strings.NewReader(""), &out, &errOut)
	if code == 0 {
		t.Fatalf("expected failure")
	}
	if strings.Contains(errOut.String(), "缺少") || strings.Contains(errOut.String(), "平台") {
		t.Fatalf("error not localized: %q", errOut.String())
	}
}

func TestEnglishCAError(t *testing.T) {
	dir := setup(t)
	out := filepath.Join(t.TempDir(), "ca")
	var outBuf, errOut bytes.Buffer
	code := Run([]string{"--lang", "en-US", "--config-dir", dir, "ca", "create", "--out", out, "--cn", ""}, strings.NewReader(""), &outBuf, &errOut)
	if code != 4 {
		t.Fatalf("code = %d err=%q", code, errOut.String())
	}
	if strings.Contains(errOut.String(), "不能为空") {
		t.Fatalf("error not localized: %q", errOut.String())
	}
	if !strings.Contains(errOut.String(), "CN must not be empty") {
		t.Fatalf("unexpected error: %q", errOut.String())
	}
}

func TestExactLanguageName(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run([]string{"--lang", "en"}, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(errOut.String(), "en-US") {
		t.Fatalf("error does not list available languages: %q", errOut.String())
	}
}

func TestEnglishErrorMatrix(t *testing.T) {
	dir := setup(t)
	outCA := filepath.Join(t.TempDir(), "ca")
	cases := []struct {
		name string
		args []string
		code string
	}{
		{"ca-create", []string{"ca", "create", "--out", outCA, "--cn", ""}, "ca.create.cn_empty"},
		{"ca-status", []string{"ss", "ca", "status"}, "ca.missing_path"},
		{"runtime-sync", []string{"ss", "clients", "--sync"}, "app.clients_unsupported"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"--lang", "en-US", "--config-dir", dir}, tc.args...)
			var out, errOut bytes.Buffer
			if code := Run(args, strings.NewReader(""), &out, &errOut); code != 4 {
				t.Fatalf("text code = %d err=%q", code, errOut.String())
			}
			if strings.Contains(errOut.String(), "平台") || strings.Contains(errOut.String(), "凭据") {
				t.Fatalf("text error not localized: %q", errOut.String())
			}
			var env struct {
				OK    bool `json:"ok"`
				Error struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			jsonArgs := append([]string{"--lang", "en-US", "--config-dir", dir}, tc.args...)
			jsonArgs = append(jsonArgs, "--json")
			var jout, jerr bytes.Buffer
			if code := Run(jsonArgs, strings.NewReader(""), &jout, &jerr); code != 4 {
				t.Fatalf("json code = %d err=%q", code, jerr.String())
			}
			if err := json.Unmarshal(jerr.Bytes(), &env); err != nil {
				t.Fatalf("invalid json: %v %q", err, jerr.String())
			}
			if env.OK || env.Error.Code != tc.code || env.Error.Message == "" {
				t.Fatalf("envelope = %+v", env)
			}
		})
	}
}

func TestJSONUsageAndParse(t *testing.T) {
	dir := setup(t)
	cases := [][]string{
		{"ss", "issue", "--json"},
		{"ss", "list", "--json", "--bogus"},
	}
	for _, args := range cases {
		full := append([]string{"--lang", "en-US", "--config-dir", dir}, args...)
		var out, errOut bytes.Buffer
		if code := Run(full, strings.NewReader(""), &out, &errOut); code != 2 {
			t.Fatalf("%v: code=%d err=%q", args, code, errOut.String())
		}
		var env struct {
			OK    bool `json:"ok"`
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(errOut.Bytes(), &env); err != nil {
			t.Fatalf("%v: invalid json: %v %q", args, err, errOut.String())
		}
		if env.OK || env.Error.Code != "cli.usage" {
			t.Fatalf("%v: envelope = %+v", args, env)
		}
	}
}

func TestImportUsage(t *testing.T) {
	dir := setup(t)
	var out, errOut bytes.Buffer
	if code := Run([]string{"--config-dir", dir, "ss", "import"}, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(errOut.String(), "用法") && !strings.Contains(errOut.String(), "Usage") {
		t.Fatalf("missing usage: %q", errOut.String())
	}
}
