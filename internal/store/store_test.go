// 本文件测试 SQLite store 的迁移、凭据与运行态存取。
package store

import (
	"context"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/credential"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "neca.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpenConcurrent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("neca is Linux-only; Windows lock is non-blocking")
	}
	path := filepath.Join(t.TempDir(), "neca.db")
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := Open(path)
			if err != nil {
				errs <- err
				return
			}
			_ = s.Close()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestCredentialAndArtifact(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	c := credential.Credential{
		ID: credential.NewID("ss", "ikev2", "alice"), Platform: "ss", InstanceID: "ikev2",
		Name: "alice", Kind: credential.KindX509, Status: credential.StatusActive,
		Serial: "01", NotAfter: time.Now().Add(24 * time.Hour),
	}
	if err := s.SaveCredential(ctx, c); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetCredential(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "alice" || got.Status != credential.StatusActive {
		t.Fatalf("unexpected credential: %+v", got)
	}
	c.Status = credential.StatusRevoked
	if err := s.SaveCredential(ctx, c); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetCredential(ctx, c.ID)
	if got.Status != credential.StatusRevoked {
		t.Fatalf("status not updated: %+v", got)
	}
	if list, err := s.ListCredentials(ctx, "ss"); err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if list, _ := s.ListCredentials(ctx, "op"); len(list) != 0 {
		t.Fatal("op list should be empty")
	}
	a := credential.Artifact{ID: "a1", CredentialID: c.ID, Type: "p12", Path: "/tmp/a.p12", Mode: "0600"}
	if err := s.SaveArtifact(ctx, a); err != nil {
		t.Fatal(err)
	}
	arts, err := s.ListArtifacts(ctx, c.ID)
	if err != nil || len(arts) != 1 || arts[0].Type != "p12" {
		t.Fatalf("artifacts = %v, %v", arts, err)
	}
}

func TestRuntimeSnapshots(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	now := time.Now().UTC()
	if err := s.ReplaceOpenVPNClients(ctx, "op/tcp", []OpenVPNClient{
		{CN: "a", VirtualIP: "10.0.0.2", BytesRx: 1, BytesTx: 2},
		{CN: "b", VirtualIP: "10.0.0.3"},
	}, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT count(*) FROM openvpn_clients WHERE instance_id=?`, "op/tcp"); n != 2 {
		t.Fatalf("clients = %d", n)
	}
	if err := s.ReplaceOpenVPNClients(ctx, "op/tcp", []OpenVPNClient{{CN: "c"}}, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT count(*) FROM openvpn_clients WHERE instance_id=?`, "op/tcp"); n != 1 {
		t.Fatalf("clients after replace = %d", n)
	}
	if err := s.ReplaceConnections(ctx, "ss/ikev2", []Connection{{Name: "roadwarrior", Kind: "ike", Enabled: true}}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplacePools(ctx, "ss/ikev2", []Pool{{Name: "pool1", CIDR: "10.8.0.0/24"}}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertCRL(ctx, CRL{Issuer: "ca", Path: "/tmp/crl.pem", SHA256: "x", NextUpdate: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveConfigSnapshot(ctx, ConfigSnapshot{InstanceID: "ss/ikev2", File: "swanctl.conf", SHA256: "h", ParsedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendReloadEvent(ctx, "ss/ikev2", now, true, "ok"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT count(*) FROM connections`); n != 1 {
		t.Fatalf("connections = %d", n)
	}
	if n := count(t, s, `SELECT count(*) FROM pools`); n != 1 {
		t.Fatalf("pools = %d", n)
	}
	if n := count(t, s, `SELECT count(*) FROM reload_events`); n != 1 {
		t.Fatalf("events = %d", n)
	}
}

func count(t *testing.T, s *Store, query string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
