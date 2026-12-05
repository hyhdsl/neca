// 本文件测试平台与 flag 的严格边界。
package cli3

import (
	"bytes"
	"strings"
	"testing"
)

func TestStrictFlagBoundaries(t *testing.T) {
	cases := [][]string{
		{"ss", "list", "--platform", "op"},
		{"ss", "issue", "alice", "--dry-run"},
		{"ss", "list", "--sync"},
		{"ss", "revoke", "alice", "--yes"},
		{"ca", "create", "--platform", "ss"},
		{"ca", "restore", "--file", "x", "--out", "y"},
	}
	for _, args := range cases {
		var out, errOut bytes.Buffer
		if code := Run(args, strings.NewReader(""), &out, &errOut); code != 2 {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, out.String(), errOut.String())
		}
		if strings.TrimSpace(errOut.String()) == "" {
			t.Fatalf("%v: empty error", args)
		}
	}
}
