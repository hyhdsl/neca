// 本文件测试 OpenVPN 签发/.ovpn/吊销命令序列。
package op

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/runner"
)

type fakeRunner struct {
	commands []runner.Command
	cert     []byte
}

func (f *fakeRunner) Run(_ context.Context, cmd runner.Command) (*runner.Result, error) {
	f.commands = append(f.commands, cmd)
	for i := 0; i+1 < len(cmd.Argv); i++ {
		if cmd.Argv[i] == "-keyout" {
			_ = os.WriteFile(cmd.Argv[i+1], []byte("dummy-key"), 0o600)
		}
	}
	if len(cmd.Argv) > 1 && cmd.Argv[1] == "ca" {
		for i := 0; i+1 < len(cmd.Argv); i++ {
			if cmd.Argv[i] == "-out" {
				_ = os.WriteFile(cmd.Argv[i+1], f.cert, 0o600)
			}
		}
	}
	return &runner.Result{Command: cmd.Argv}, nil
}

func testCertPEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "alice"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestIssueWithOVPN(t *testing.T) {
	dir := t.TempDir()
	caCert := filepath.Join(dir, "ca.crt")
	tlsKey := filepath.Join(dir, "tls-crypt.key")
	_ = os.WriteFile(caCert, testCertPEM(t), 0o644)
	_ = os.WriteFile(tlsKey, []byte("TLSKEY"), 0o600)
	cfg := &config.Config{
		Platform: config.PlatformOP,
		Layout:   config.LayoutEasyRSA3,
		Paths: map[string]string{
			"caConf":      filepath.Join(dir, "openssl.cnf"),
			"caCert":      caCert,
			"clientsDir":  filepath.Join(dir, "clients"),
			"tlsCryptKey": tlsKey,
		},
		Instances: []config.Instance{
			{ID: "tcp", Service: "openvpn-tcp", Proto: "tcp", Port: 443, Remote: "vpn.example", Dev: "tap"},
			{ID: "udp", Service: "openvpn-udp", Proto: "udp", Port: 1194, Remote: "vpn.example", Dev: "tap"},
		},
		Profiles: map[string]config.Profile{"client": {Days: 1, KeyBits: 2048}},
	}
	_ = os.WriteFile(cfg.Paths["caConf"], []byte("[ ca ]"), 0o600)
	fr := &fakeRunner{cert: testCertPEM(t)}
	d, err := NewWithRunner(cfg, fr)
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.Issue(context.Background(), platform.IssueRequest{Name: "alice", Profile: "client"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 4 {
		t.Fatalf("files = %v", res.Files)
	}
	body, err := os.ReadFile(res.Files["tcp.ovpn"])
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{"proto tcp", "remote vpn.example 443", "dev tap", "<tls-crypt>", "TLSKEY"} {
		if !strings.Contains(text, want) {
			t.Fatalf("ovpn missing %q: %s", want, text)
		}
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(res.Files["key"])
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("key mode = %o", info.Mode().Perm())
		}
	}
}

func TestIssueWithClientCABundle(t *testing.T) {
	dir := t.TempDir()
	caCert := filepath.Join(dir, "ca.crt")
	bundle := filepath.Join(dir, "client-bundle.pem")
	tlsKey := filepath.Join(dir, "tls-crypt.key")
	cert := testCertPEM(t)
	_ = os.WriteFile(caCert, cert, 0o644)
	_ = os.WriteFile(bundle, append(append([]byte{}, cert...), cert...), 0o600)
	_ = os.WriteFile(tlsKey, []byte("TLSKEY"), 0o600)
	cfg := &config.Config{
		Platform: config.PlatformOP,
		Layout:   config.LayoutEasyRSA3,
		Paths: map[string]string{
			"caConf":             filepath.Join(dir, "openssl.cnf"),
			"caCert":             caCert,
			"clientCABundleFile": bundle,
			"clientsDir":         filepath.Join(dir, "clients"),
			"tlsCryptKey":        tlsKey,
		},
		Instances: []config.Instance{{ID: "tcp", Service: "openvpn-tcp", Proto: "tcp", Port: 443, Remote: "vpn.example", Dev: "tap"}},
		Profiles:  map[string]config.Profile{"client": {Days: 1, KeyBits: 2048}},
	}
	_ = os.WriteFile(cfg.Paths["caConf"], []byte("[ ca ]"), 0o600)
	d, err := NewWithRunner(cfg, &fakeRunner{cert: cert})
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.Issue(context.Background(), platform.IssueRequest{Name: "alice", Profile: "client"})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(res.Files["tcp.ovpn"])
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(body), "BEGIN CERTIFICATE"); got != 3 {
		t.Fatalf("certificate count = %d, want 3", got)
	}
}

func TestRevokeAndDeploy(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		Platform: config.PlatformOP,
		Layout:   config.LayoutEasyRSA3,
		Paths: map[string]string{
			"caConf":       filepath.Join(dir, "openssl.cnf"),
			"clientsDir":   dir,
			"crlFile":      filepath.Join(dir, "crl.pem"),
			"deployCrlDir": filepath.Join(dir, "deploy"),
		},
		Instances: []config.Instance{{ID: "tcp", Service: "openvpn-tcp"}},
		Exec:      config.Exec{Actions: map[string]config.Action{"reload": {Argv: []string{"true"}, Host: true}}},
	}
	_ = os.WriteFile(cfg.Paths["caConf"], []byte("[ ca ]"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "alice.crt"), testCertPEM(t), 0o644)
	fr := &fakeRunner{cert: testCertPEM(t)}
	d, err := NewWithRunner(cfg, fr)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Revoke(context.Background(), platform.CredentialRef{Name: "alice"}, "keyCompromise"); err != nil {
		t.Fatal(err)
	}
	if len(fr.commands) < 3 {
		t.Fatalf("commands = %d", len(fr.commands))
	}
	if _, err := os.Stat(filepath.Join(dir, "deploy", "crl.pem")); err != nil {
		t.Fatalf("deployed crl missing: %v", err)
	}
}
