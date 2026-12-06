// 本文件验证 core 写适配在启用前不会接触 core。
package necah

import (
	"context"
	"errors"
	"testing"
)

func TestDisabledWriteAdapterNeverWrites(t *testing.T) {
	svc := AppWriteService{Enabled: false}
	ctx := context.Background()
	if _, err := svc.Issue(ctx, WriteIssueRequest{Platform: "ss", Name: "test", Confirm: true}); !errors.Is(err, ErrWriteDisabled) {
		t.Fatalf("issue: got %v", err)
	}
	if err := svc.Revoke(ctx, WriteRevokeRequest{Platform: "ss", Name: "test", Confirm: true}); !errors.Is(err, ErrWriteDisabled) {
		t.Fatalf("revoke: got %v", err)
	}
	if _, err := svc.Renew(ctx, WriteRenewRequest{Platform: "ss", Name: "test", Confirm: true}); !errors.Is(err, ErrWriteDisabled) {
		t.Fatalf("renew: got %v", err)
	}
}

func TestEnabledWriteAdapterRequiresConfirmBeforeCore(t *testing.T) {
	svc := AppWriteService{Enabled: true}
	ctx := context.Background()
	if _, err := svc.Issue(ctx, WriteIssueRequest{Platform: "ss", Name: "test"}); !errors.Is(err, ErrConfirmRequired) {
		t.Fatalf("issue without confirm: got %v", err)
	}
	if err := svc.Revoke(ctx, WriteRevokeRequest{Platform: "ss", Name: "test"}); !errors.Is(err, ErrConfirmRequired) {
		t.Fatalf("revoke without confirm: got %v", err)
	}
	if _, err := svc.Renew(ctx, WriteRenewRequest{Platform: "ss", Name: "test"}); !errors.Is(err, ErrConfirmRequired) {
		t.Fatalf("renew without confirm: got %v", err)
	}
}
