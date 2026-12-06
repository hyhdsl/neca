// 本文件验证吊销原因必须在交给 openssl 前被拒绝。
package app

import (
	"context"
	"testing"

	"github.com/hyhdsl/neca/internal/platform"
)

func TestRevokeRejectsInvalidReason(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.UseDriver(&renewDriver{})
	if err := a.Revoke(context.Background(), "ss", platform.CredentialRef{Name: "alice"}, "write-e2e"); err == nil {
		t.Fatal("invalid revocation reason must fail")
	}
}
