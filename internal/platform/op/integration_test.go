//go:build integration

// 本文件在测试机用真实 openssl 验证 OpenVPN 签发/.ovpn/吊销/CRL/reload。
package op

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/platform"
)

func TestRealOpenSSL(t *testing.T) {
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl not installed")
	}
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "newcerts"), 0o700)
	index := filepath.Join(dir, "index.txt")
	serial := filepath.Join(dir, "serial")
	crlnumber := filepath.Join(dir, "crlnumber")
	caKey := filepath.Join(dir, "ca.key")
	caCert := filepath.Join(dir, "ca.crt")
	conf := filepath.Join(dir, "openssl.cnf")
	for _, f := range []string{index, serial, crlnumber} {
		_ = os.WriteFile(f, []byte(""), 0o600)
	}
	_ = os.WriteFile(serial, []byte("2000\n"), 0o600)
	_ = os.WriteFile(crlnumber, []byte("2000\n"), 0o600)
	confBody := fmt.Sprintf(`[ ca ]
default_ca = CA_default

[ CA_default ]
dir = %s
database = $dir/index.txt
new_certs_dir = $dir/newcerts
certificate = $dir/ca.crt
private_key = $dir/ca.key
serial = $dir/serial
crlnumber = $dir/crlnumber
default_md = sha256
default_days = 365
default_crl_days = 30
policy = policy_any
x509_extensions = usr_cert

[ policy_any ]
commonName = supplied

[ usr_cert ]
basicConstraints = CA:FALSE
keyUsage = digitalSignature,keyEncipherment
extendedKeyUsage = clientAuth
`, dir)
	_ = os.WriteFile(conf, []byte(confBody), 0o600)
	run := func(args ...string) {
		t.Helper()
		out, err := exec.Command("openssl", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("openssl %v: %v\n%s", args, err, out)
		}
	}
	run("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-keyout", caKey, "-out", caCert, "-days", "2", "-subj", "/CN=Neca OP Test CA")
	tlsKey := filepath.Join(dir, "tls-crypt.key")
	_ = os.WriteFile(tlsKey, []byte("TEST-TLS-CRYPT"), 0o600)
	cfg := &config.Config{
		Platform: config.PlatformOP,
		Layout:   config.LayoutEasyRSA3,
		Paths: map[string]string{
			"caConf":       conf,
			"caCert":       caCert,
			"clientsDir":   filepath.Join(dir, "clients"),
			"crlFile":      filepath.Join(dir, "crl.pem"),
			"deployCrlDir": filepath.Join(dir, "deploy"),
			"tlsCryptKey":  tlsKey,
		},
		Instances: []config.Instance{
			{ID: "tcp", Service: "openvpn-tcp", Proto: "tcp", Port: 443, Remote: "127.0.0.1", Dev: "tap"},
			{ID: "udp", Service: "openvpn-udp", Proto: "udp", Port: 1194, Remote: "127.0.0.1", Dev: "tap"},
		},
		Profiles: map[string]config.Profile{"client": {Days: 1, KeyBits: 2048}},
		Exec:     config.Exec{Actions: map[string]config.Action{"reload": {Argv: []string{"true"}, Host: true}}},
	}
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.Issue(context.Background(), platform.IssueRequest{Name: "bob", Profile: "client"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	crt := filepath.Join(cfg.Paths["clientsDir"], "bob.crt")
	run("verify", "-CAfile", caCert, crt)
	body, err := os.ReadFile(res.Files["tcp.ovpn"])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"proto tcp", "remote 127.0.0.1 443", "<tls-crypt>", "TEST-TLS-CRYPT"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("ovpn missing %q", want)
		}
	}
	if err := d.Revoke(context.Background(), platform.CredentialRef{Name: "bob"}, "keyCompromise"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	data, _ := os.ReadFile(index)
	if !strings.Contains(string(data), "R\t") {
		t.Fatalf("index not revoked: %s", data)
	}
	run("crl", "-in", cfg.Paths["crlFile"], "-noout", "-text")
	if _, err := os.Stat(filepath.Join(cfg.Paths["deployCrlDir"], "crl.pem")); err != nil {
		t.Fatalf("deployed crl missing: %v", err)
	}
}
