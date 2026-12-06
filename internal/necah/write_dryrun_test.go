// 本文件验证 dry-run 只返回计划，不获取写锁或调用 core。
package necah

import (
	"context"
	"testing"
)

func TestDryRunDoesNotTouchCore(t *testing.T) {
	svc := AppWriteService{Enabled: true}
	ctx := context.Background()
	if res, err := svc.Issue(ctx, WriteIssueRequest{Platform: "ss", Name: "preview", Profile: "client", Confirm: true, DryRun: true}); err != nil || res == nil {
		t.Fatalf("issue dry-run: res=%v err=%v", res, err)
	}
	if err := svc.Revoke(ctx, WriteRevokeRequest{Platform: "ss", Name: "preview", Confirm: true, DryRun: true}); err != nil {
		t.Fatalf("revoke dry-run: %v", err)
	}
	if res, err := svc.Renew(ctx, WriteRenewRequest{Platform: "ss", Name: "preview", Confirm: true, DryRun: true}); err != nil || res == nil {
		t.Fatalf("renew dry-run: res=%v err=%v", res, err)
	}
}
