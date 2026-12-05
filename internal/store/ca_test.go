// 本文件测试 CA 元数据存取。
package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveGetCA(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "neca.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UTC().Truncate(time.Second)
	in := CA{Platform: "ss", CertPath: "/ca.crt", KeyPath: "/ca.key", Subject: "CN=Test CA", Fingerprint: "ABC", NotAfter: now.Add(24 * time.Hour), AdoptedAt: now}
	if err := s.SaveCA(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetCA(context.Background(), "ss")
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != in.Subject || got.Fingerprint != "ABC" || !got.NotAfter.Equal(in.NotAfter) {
		t.Fatalf("got = %+v", got)
	}
}
