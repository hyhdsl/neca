// 本文件测试 CA 代激活/退役状态迁移。
package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestCAGenerationTransitions(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "neca.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	now := time.Now().UTC()
	for _, g := range []CAGeneration{
		{Platform: "ss", Generation: 1, Dir: "/ca1", CertPath: "/ca1/ca.crt", KeyPath: "/ca1/ca.key", ConfigPath: "/ca1/openssl.cnf", IndexFile: "/ca1/index.txt", SerialFile: "/ca1/serial", CRLNumberFile: "/ca1/crlnumber", CRLFile: "/ca1/crl.pem", Fingerprint: "f1", Subject: "Old", Status: "active", CreatedAt: now},
		{Platform: "ss", Generation: 2, Dir: "/ca2", CertPath: "/ca2/ca.crt", KeyPath: "/ca2/ca.key", ConfigPath: "/ca2/openssl.cnf", IndexFile: "/ca2/index.txt", SerialFile: "/ca2/serial", CRLNumberFile: "/ca2/crlnumber", CRLFile: "/ca2/crl.pem", Fingerprint: "f2", Subject: "New", Status: "prepared", CreatedAt: now},
	} {
		if err := s.SaveCAGeneration(ctx, g); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ActivateCAGeneration(ctx, "ss", 2, now); err != nil {
		t.Fatal(err)
	}
	g1, _ := s.GetCAGeneration(ctx, "ss", 1)
	g2, _ := s.GetCAGeneration(ctx, "ss", 2)
	if g1.Status != "retiring" || g2.Status != "active" || g2.ActivatedAt.IsZero() {
		t.Fatalf("after activate: g1=%+v g2=%+v", g1, g2)
	}
	if err := s.RetireCAGeneration(ctx, "ss", 1, now); err != nil {
		t.Fatal(err)
	}
	g1, _ = s.GetCAGeneration(ctx, "ss", 1)
	if g1.Status != "retired" || g1.RetiredAt.IsZero() {
		t.Fatalf("after retire: %+v", g1)
	}
	if err := s.RetireCAGeneration(ctx, "ss", 2, now); err == nil {
		t.Fatal("active generation must not retire")
	}
}
