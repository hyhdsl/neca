// 本文件测试 strongSwan 签发/吊销/CRL/reload 的命令序列。
package ss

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
	ext      string
}

func (f *fakeRunner) Run(_ context.Context, cmd runner.Command) (*runner.Result, error) {
	f.commands = append(f.commands, cmd)
	for i := 0; i+1 < len(cmd.Argv); i++ {
		switch cmd.Argv[i] {
		case "-keyout":
			_ = os.WriteFile(cmd.Argv[i+1], []byte("dummy"), 0o600)
		case "-extfile":
			if data, err := os.ReadFile(cmd.Argv[i+1]); err == nil {
				f.ext = string(data)
			}
		}
	}
	if len(cmd.Argv) > 2 && cmd.Argv[1] == "ca" {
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
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: "alice"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestIssue(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		Platform:  config.PlatformSS,
		Layout:    config.LayoutSwanctl,
		Paths:     map[string]string{"caConf": filepath.Join(dir, "openssl.cnf"), "clientsDir": dir},
		Instances: []config.Instance{{ID: "ikev2", Service: "strongswan"}},
		Profiles:  map[string]config.Profile{"client": {Days: 30, KeyBits: 2048}},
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
	if res.Credential.Serial == "" || res.Credential.NotAfter.IsZero() {
		t.Fatalf("credential = %+v", res.Credential)
	}
	if len(fr.commands) != 2 {
		t.Fatalf("commands = %d", len(fr.commands))
	}
	if !strings.Contains(strings.Join(fr.commands[0].Argv, " "), "rsa:2048") {
		t.Fatalf("default profile not applied: %v", fr.commands[0].Argv)
	}
	if _, err := os.Stat(filepath.Join(dir, "alice.key")); err != nil {
		t.Fatalf("key missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "alice.csr")); !os.IsNotExist(err) {
		t.Fatalf("csr should be removed: %v", err)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(filepath.Join(dir, "alice.key"))
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("key mode = %o", info.Mode().Perm())
		}
	}
}

func TestIssueClientSAN(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		Platform: config.PlatformSS, Layout: config.LayoutSwanctl,
		Paths:    map[string]string{"caConf": filepath.Join(dir, "openssl.cnf"), "clientsDir": dir},
		Profiles: map[string]config.Profile{"client": {Days: 30, KeyBits: 2048, SAN: []string{"client.example", "10.0.0.2"}}},
	}
	_ = os.WriteFile(cfg.Paths["caConf"], []byte("[ ca ]"), 0o600)
	fr := &fakeRunner{cert: testCertPEM(t)}
	d, err := NewWithRunner(cfg, fr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Issue(context.Background(), platform.IssueRequest{Name: "alice", Profile: "client"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fr.ext, "subjectAltName = DNS:client.example,IP:10.0.0.2") {
		t.Fatalf("ext = %q", fr.ext)
	}
}

func TestRevokeAndReload(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		Platform: config.PlatformSS,
		Layout:   config.LayoutSwanctl,
		Paths: map[string]string{
			"caConf":       filepath.Join(dir, "openssl.cnf"),
			"clientsDir":   dir,
			"crlFile":      filepath.Join(dir, "ca.crl.pem"),
			"deployCrlDir": filepath.Join(dir, "deploy"),
		},
		Instances: []config.Instance{{ID: "ikev2", Service: "strongswan"}},
		Exec:      config.Exec{Actions: map[string]config.Action{"reload": {Argv: []string{"swanctl", "--load-creds"}}}},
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
	if _, err := os.Stat(filepath.Join(dir, "deploy", "ca.crl.pem")); err != nil {
		t.Fatalf("deployed crl missing: %v", err)
	}
}
