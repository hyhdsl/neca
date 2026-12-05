// 本文件测试 WG 管理块、签发、列表与吊销。
package wg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/runner"
)

type fakeRunner struct {
	commands []runner.Command
	stdout   string
	err      error
}

func (f *fakeRunner) Run(_ context.Context, cmd runner.Command) (*runner.Result, error) {
	f.commands = append(f.commands, cmd)
	if f.err != nil {
		return nil, f.err
	}
	return &runner.Result{Command: cmd.Argv, Stdout: f.stdout}, nil
}

func setup(t *testing.T) (*config.Config, *fakeRunner, string) {
	t.Helper()
	dir := t.TempDir()
	configFile := filepath.Join(dir, "wg0.conf")
	body := "[Interface]\nPrivateKey = server-key\nAddress = 10.66.0.1/24\nListenPort = 51820\n\n# neca:begin\n# neca:end\n"
	if err := os.WriteFile(configFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	serverPub := filepath.Join(dir, "server.pub")
	if err := os.WriteFile(serverPub, []byte("SERVERPUB"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Platform: config.PlatformWG, Layout: config.LayoutWGQuick,
		Pool: "10.66.0.0/24", Endpoint: "vpn.example:51820", DNS: "1.1.1.1", Keepalive: 25,
		Instances: []config.Instance{{ID: "wg0", Service: "wg-quick@wg0"}},
		Paths: map[string]string{
			"configFile":      configFile,
			"serverPublicKey": serverPub,
			"clientsDir":      filepath.Join(dir, "clients"),
		},
	}
	return cfg, &fakeRunner{stdout: "stripped"}, configFile
}

func TestIssueAllocatesAndPreservesManual(t *testing.T) {
	cfg, fr, configFile := setup(t)
	d, err := NewWithRunner(cfg, fr)
	if err != nil {
		t.Fatal(err)
	}
	first, err := d.Issue(context.Background(), platform.IssueRequest{Name: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Metadata["allowedIp"] != "10.66.0.2" {
		t.Fatalf("ip = %s", first.Metadata["allowedIp"])
	}
	conf, err := os.ReadFile(first.Files["conf"])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Address = 10.66.0.2/32", "PublicKey = SERVERPUB", "Endpoint = vpn.example:51820", "DNS = 1.1.1.1"} {
		if !strings.Contains(string(conf), want) {
			t.Fatalf("conf missing %q", want)
		}
	}
	second, err := d.Issue(context.Background(), platform.IssueRequest{Name: "bob"})
	if err != nil {
		t.Fatal(err)
	}
	if second.Metadata["allowedIp"] != "10.66.0.3" {
		t.Fatalf("second ip = %s", second.Metadata["allowedIp"])
	}
	data, _ := os.ReadFile(configFile)
	text := string(data)
	if !strings.Contains(text, "[Interface]") || !strings.Contains(text, "PrivateKey = server-key") {
		t.Fatalf("manual config lost: %s", text)
	}
	for _, want := range []string{"# neca:name alice", "# neca:name bob", "AllowedIPs = 10.66.0.2/32", "AllowedIPs = 10.66.0.3/32"} {
		if !strings.Contains(text, want) {
			t.Fatalf("config missing %q: %s", want, text)
		}
	}
	creds, err := d.List(context.Background())
	if err != nil || len(creds) != 2 {
		t.Fatalf("list = %v, %v", creds, err)
	}
}

func TestRevokeRemovesPeerAndReloads(t *testing.T) {
	cfg, fr, configFile := setup(t)
	d, err := NewWithRunner(cfg, fr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Issue(context.Background(), platform.IssueRequest{Name: "alice"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Issue(context.Background(), platform.IssueRequest{Name: "bob"}); err != nil {
		t.Fatal(err)
	}
	fr.commands = nil
	if err := d.Revoke(context.Background(), platform.CredentialRef{Name: "alice"}, "removed"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(configFile)
	if strings.Contains(string(data), "# neca:name alice") {
		t.Fatalf("alice still present: %s", data)
	}
	if !strings.Contains(string(data), "# neca:name bob") {
		t.Fatalf("bob removed: %s", data)
	}
	if len(fr.commands) != 2 {
		t.Fatalf("commands = %v", fr.commands)
	}
	if fr.commands[0].Argv[0] != "wg-quick" || fr.commands[1].Argv[0] != "wg" || fr.commands[1].Stdin != "stripped" {
		t.Fatalf("reload commands = %+v", fr.commands)
	}
}

func TestDuplicateName(t *testing.T) {
	cfg, fr, _ := setup(t)
	d, err := NewWithRunner(cfg, fr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Issue(context.Background(), platform.IssueRequest{Name: "alice"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Issue(context.Background(), platform.IssueRequest{Name: "alice"}); err == nil {
		t.Fatal("expected duplicate error")
	}
}
