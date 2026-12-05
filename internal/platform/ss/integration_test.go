//go:build integration

// 本文件在测试机用真实 openssl 验证 strongSwan 签发/吊销/CRL/reload。
package ss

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
	newcerts := filepath.Join(dir, "newcerts")
	if err := os.MkdirAll(newcerts, 0o700); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dir, "index.txt")
	serial := filepath.Join(dir, "serial")
	crlnumber := filepath.Join(dir, "crlnumber")
	caKey := filepath.Join(dir, "ca.key")
	caCert := filepath.Join(dir, "ca.crt")
	conf := filepath.Join(dir, "openssl.cnf")
	for _, f := range []string{index, serial, crlnumber} {
		if err := os.WriteFile(f, []byte(""), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(serial, []byte("1000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(crlnumber, []byte("1000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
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
	if err := os.WriteFile(conf, []byte(confBody), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		out, err := exec.Command("openssl", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("openssl %v: %v\n%s", args, err, out)
		}
	}
	run("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-keyout", caKey, "-out", caCert,
		"-days", "2", "-subj", "/CN=Neca Test CA")

	cfg := &config.Config{
		Platform: config.PlatformSS,
		Layout:   config.LayoutSwanctl,
		Paths: map[string]string{
			"caConf":       conf,
			"caCert":       caCert,
			"caKey":        caKey,
			"indexFile":    index,
			"clientsDir":   filepath.Join(dir, "clients"),
			"crlFile":      filepath.Join(dir, "ca.crl.pem"),
			"deployCrlDir": filepath.Join(dir, "deploy"),
		},
		Instances: []config.Instance{{ID: "ikev2", Service: "strongswan"}},
		Profiles:  map[string]config.Profile{"client": {Days: 1, KeyBits: 2048}},
		Exec:      config.Exec{Actions: map[string]config.Action{"reload": {Argv: []string{"true"}, Host: true}}},
	}
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.Issue(context.Background(), platform.IssueRequest{Name: "alice", Profile: "client"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if res.Credential.Serial == "" || res.Credential.NotAfter.IsZero() {
		t.Fatalf("credential = %+v", res.Credential)
	}
	crt := filepath.Join(cfg.Paths["clientsDir"], "alice.crt")
	run("verify", "-CAfile", caCert, crt)
	if err := d.Revoke(context.Background(), platform.CredentialRef{Name: "alice"}, "keyCompromise"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	data, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "R\t") {
		t.Fatalf("index not revoked: %s", data)
	}
	crl := cfg.Paths["crlFile"]
	if _, err := os.Stat(crl); err != nil {
		t.Fatalf("crl missing: %v", err)
	}
	run("crl", "-in", crl, "-noout", "-text")
	if _, err := os.Stat(filepath.Join(cfg.Paths["deployCrlDir"], "ca.crl.pem")); err != nil {
		t.Fatalf("deployed crl missing: %v", err)
	}
}
