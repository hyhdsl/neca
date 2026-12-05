// 本文件测试服务端证书的 SAN/EKU 命令序列。
package ss

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/platform"
)

func TestIssueServer(t *testing.T) {
	dir := t.TempDir()
	caConf := filepath.Join(dir, "openssl.cnf")
	caCert := filepath.Join(dir, "ca.crt")
	_ = os.WriteFile(caConf, []byte("[ ca ]"), 0o600)
	_ = os.WriteFile(caCert, testCertPEM(t), 0o644)
	cfg := &config.Config{
		Platform: config.PlatformSS, Layout: config.LayoutSwanctl,
		Paths: map[string]string{
			"caConf": caConf, "caCert": caCert, "clientsDir": filepath.Join(dir, "clients"),
		},
		Profiles: map[string]config.Profile{
			"server": {Days: 1, KeyBits: 2048, SAN: []string{"vpn.example", "10.0.0.1"}},
		},
	}
	fr := &fakeRunner{cert: testCertPEM(t)}
	d, err := NewWithRunner(cfg, fr)
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.Issue(context.Background(), platform.IssueRequest{Name: "gateway", Server: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Credential.Profile != "server" {
		t.Fatalf("profile = %s", res.Credential.Profile)
	}
	foundAddext := false
	for _, cmd := range fr.commands {
		for i := 0; i+1 < len(cmd.Argv); i++ {
			if cmd.Argv[i] == "-addext" && strings.Contains(cmd.Argv[i+1], "DNS:vpn.example,IP:10.0.0.1") {
				foundAddext = true
			}
		}
	}
	if !foundAddext {
		t.Fatalf("addext not found: %+v", fr.commands)
	}
	for _, want := range []string{"extendedKeyUsage = serverAuth", "subjectAltName = DNS:vpn.example,IP:10.0.0.1"} {
		if !strings.Contains(fr.ext, want) {
			t.Fatalf("ext missing %q: %s", want, fr.ext)
		}
	}
}
