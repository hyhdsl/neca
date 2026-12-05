// 本文件测试签发事务的回滚。
package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/credential"
)

func TestSaveIssueBundleRollback(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "neca.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := credential.Credential{
		ID: "ss/ikev2/alice", Platform: "ss", InstanceID: "ikev2", Name: "alice",
		Kind: credential.KindX509, Status: credential.StatusActive, CreatedAt: time.Now(),
	}
	arts := []credential.Artifact{{ID: "", CredentialID: c.ID, Type: "cert", Path: "/tmp/a.crt"}}
	if err := s.SaveIssueBundle(context.Background(), c, arts, nil); err == nil {
		t.Fatal("expected artifact error")
	}
	if _, err := s.GetCredential(context.Background(), c.ID); err != sql.ErrNoRows {
		t.Fatalf("credential should be rolled back, got %v", err)
	}
}
