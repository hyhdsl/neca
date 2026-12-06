// 本文件测试运行器的 dry-run、前缀与参数校验。
package runner

import (
	"context"
	"strings"
	"testing"
)

func TestDryRun(t *testing.T) {
	r := Runner{Prefix: []string{"docker", "exec", "c"}, DryRun: true}
	res, err := r.Run(context.Background(), Command{Argv: []string{"swanctl", "--load-creds"}})
	if err != nil {
		t.Fatal(err)
	}
	if !res.DryRun || len(res.Command) != 5 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Command[0] != "docker" || res.Command[4] != "--load-creds" {
		t.Fatalf("argv = %v", res.Command)
	}
}

func TestHostSkipsPrefix(t *testing.T) {
	r := Runner{Prefix: []string{"docker", "exec", "c"}, DryRun: true}
	res, err := r.Run(context.Background(), Command{Argv: []string{"systemctl", "reload", "openvpn"}, Host: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Command[0] != "systemctl" {
		t.Fatalf("argv = %v", res.Command)
	}
}

func TestInvalidCommand(t *testing.T) {
	r := Runner{DryRun: true}
	if _, err := r.Run(context.Background(), Command{}); err == nil {
		t.Fatal("empty command must fail")
	}
	if _, err := r.Run(context.Background(), Command{Argv: []string{" "}}); err == nil {
		t.Fatal("blank argument must fail")
	}
}

func TestErrorRedactsSecrets(t *testing.T) {
	e := &Error{Code: "runner.exit", Command: "openssl", Stderr: "-----BEGIN " + "PRIVATE " + "KEY-----\nabc\n-----END " + "PRIVATE " + "KEY-----"}
	if strings.Contains(e.Error(), "abc") {
		t.Fatalf("private key leaked: %s", e.Error())
	}
	if !strings.Contains(e.Error(), "REDACTED") {
		t.Fatalf("not redacted: %s", e.Error())
	}
}

func TestRedact(t *testing.T) {
	cases := map[string]string{
		"password=hunter2":        "password=***",
		"token: abc":              "token: ***",
		"Authorization: Bearer x": "Authorization: Bearer ***",
		"plain text":              "plain text",
	}
	for in, want := range cases {
		if got := Redact(in); got != want {
			t.Fatalf("Redact(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Redact("-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----"); !strings.Contains(got, "REDACTED") {
		t.Fatalf("PEM not redacted: %q", got)
	}
}
