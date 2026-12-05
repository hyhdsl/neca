// 本文件测试平台与 flag 的严格边界。
package cli3

import (
	"bytes"
	"strings"
	"testing"
)

func TestSplitCompositePlatforms(t *testing.T) {
	got, err := splitCompositePlatforms("ss+op+wg")
	if err != nil || strings.Join(got, ",") != "ss,op,wg" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	for _, bad := range []string{"ss", "ss+", "+op", "ss+ss", "ss&op"} {
		if _, err := splitCompositePlatforms(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestStrictFlagBoundaries(t *testing.T) {
	cases := [][]string{
		{"ss", "list", "--platform", "op"},
		{"ss", "issue", "alice", "--dry-run"},
		{"ss", "list", "--sync"},
		{"ss", "revoke", "alice", "--yes"},
		{"ss+op", "list", "--sync"},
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
