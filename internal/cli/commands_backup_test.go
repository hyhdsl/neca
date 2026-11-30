// 本文件测试 backup create 参数解析。
package cli

import "testing"

func TestParseBackupArgs(t *testing.T) {
	const fpr = "0123456789ABCDEF0123456789ABCDEF01234567"
	parsed, err := parseBackupArgs([]string{"--root", "/srv/neca", "--out", "/root/b.gpg",
		"--include", "pki,config", "--gpg-recipient", fpr, "--gpg-recipient", "ABCDEF0123456789",
		"--gpg-homedir", "/root/.gnupg"})
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Root != "/srv/neca" || parsed.OutPath != "/root/b.gpg" || parsed.GPGHome != "/root/.gnupg" {
		t.Fatalf("parsed = %+v", parsed)
	}
	if len(parsed.Includes) != 2 || parsed.Includes[0] != "pki" || parsed.Includes[1] != "config" {
		t.Fatalf("includes = %v", parsed.Includes)
	}
	if len(parsed.Recipients) != 2 {
		t.Fatalf("recipients = %v", parsed.Recipients)
	}
	for _, args := range [][]string{
		{"--out", "/x.gpg", "--gpg-recipient", fpr, "--include"},
		{"--out", "/x.gpg", "--gpg-recipient"},
		{"--gpg-recipient", fpr, "--out", "/x.gpg", "extra"},
	} {
		if _, err := parseBackupArgs(args); err == nil {
			t.Fatalf("args %v should fail", args)
		}
	}
}
