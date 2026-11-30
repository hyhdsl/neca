// 本文件测试 v4 主组/executor 权利能力矩阵与证书 profile 授权。
package necap

import (
	"context"
	"testing"
)

func sameCaps(got, want []Capability) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestCapabilityMatrixPerRole(t *testing.T) {
	cases := []struct {
		role   string
		rights []Capability
		want   []Capability
	}{
		{GroupRead, nil, []Capability{CapView}},
		{GroupExecutor, []Capability{CapIssue, CapDownload}, []Capability{CapView, CapDownload, CapIssue}},
		{GroupExecutor, []Capability{CapRevoke}, []Capability{CapView, CapRevoke}},
		{GroupAdministrator, nil, []Capability{CapView, CapDownload, CapIssue, CapRevoke, CapUnrevoke, CapDelete, CapEditUser, CapAdmin}},
	}
	for _, tt := range cases {
		got := CapabilitiesForRole(tt.role, tt.rights)
		if !sameCaps(got, tt.want) {
			t.Fatalf("%s/%v 能力 = %v, want %v", tt.role, tt.rights, got, tt.want)
		}
	}
}

func TestExecutorRightsValidation(t *testing.T) {
	got, err := NormalizeExecutorRights([]string{"issue", "download", "issue"})
	if err != nil {
		t.Fatal(err)
	}
	if !sameCaps(got, []Capability{CapDownload, CapIssue}) {
		t.Fatalf("规范化权利 = %v", got)
	}
	if _, err := NormalizeExecutorRights([]string{"edit-user"}); err == nil {
		t.Fatal("edit-user 不得作为 executor 权利")
	}
	if _, err := NormalizeExecutorRights([]string{"bogus"}); err == nil {
		t.Fatal("未知权利应被拒绝")
	}
	if _, err := NormalizeRole(GroupWrite); err == nil {
		t.Fatal("write 不得作为主组")
	}
	if !IsWriteRole(GroupExecutor) || !IsWriteRole(GroupAdministrator) || IsWriteRole(GroupRead) {
		t.Fatal("write 派生判断错误")
	}
}

func TestCertProfileAuthorization(t *testing.T) {
	issueCaps := CapabilitiesForRole(GroupExecutor, []Capability{CapIssue})
	if !CanIssueProfile(issueCaps, CertProfileUser) {
		t.Fatal("executor issue 必须能签发用户证书")
	}
	if CanIssueProfile(issueCaps, CertProfileServer) || CanIssueProfile(issueCaps, CertProfileCA) {
		t.Fatal("executor 不得签发服务器/CA 证书")
	}
	downloadCaps := CapabilitiesForRole(GroupExecutor, []Capability{CapDownload})
	if !CanDownloadProfile(downloadCaps, CertProfileUser) {
		t.Fatal("executor download 应能下载用户证书")
	}
	if CanDownloadProfile(downloadCaps, CertProfileServer) || CanDownloadProfile(downloadCaps, CertProfileCA) {
		t.Fatal("executor 不得下载服务器/CA 证书包")
	}
	adminCaps := CapabilitiesForRole(GroupAdministrator, nil)
	for _, profile := range []CertProfile{CertProfileUser, CertProfileServer, CertProfileCA} {
		if !CanIssueProfile(adminCaps, profile) || !CanDownloadProfile(adminCaps, profile) {
			t.Fatalf("administrator 必须能签发/下载 %s", profile)
		}
	}
	readCaps := CapabilitiesForRole(GroupRead, nil)
	for _, profile := range []CertProfile{CertProfileUser, CertProfileServer, CertProfileCA} {
		if CanIssueProfile(readCaps, profile) || CanDownloadProfile(readCaps, profile) {
			t.Fatalf("read 不得签发/下载 %s", profile)
		}
	}
	if !ValidCertProfile(CertProfileUser) || ValidCertProfile(CertProfile("bogus")) {
		t.Fatal("profile 校验错误")
	}
}

func TestStoreCapabilitiesFollowRole(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	testUser(t, store, "root2")
	user := testUser(t, store, "alice")

	caps, err := store.Capabilities(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !RequiresAdmin(caps) || !HasCapability(caps, CapEditUser) {
		t.Fatalf("administrator 应具备 admin/edit-user: %v", caps)
	}
	if _, err := store.SetUserRole(ctx, user.ID, GroupExecutor, []string{"issue", "delete"}); err != nil {
		t.Fatal(err)
	}
	caps, err = store.Capabilities(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !HasCapability(caps, CapIssue) || !HasCapability(caps, CapDelete) {
		t.Fatalf("executor 能力不足: %v", caps)
	}
	if HasCapability(caps, CapAdmin) || HasCapability(caps, CapDownload) {
		t.Fatalf("不应获得 admin/download: %v", caps)
	}
	if _, err := store.SetUserRole(ctx, user.ID, GroupRead, []string{"issue"}); err == nil {
		t.Fatal("read 不得设置 executor 权利")
	}
	if _, err := store.SetUserRole(ctx, user.ID, GroupExecutor, nil); err == nil {
		t.Fatal("executor 至少需要一个权利")
	}
}
