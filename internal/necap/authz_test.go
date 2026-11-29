// 本文件测试 v2 能力矩阵、组并集与证书 profile 授权。
package necap

import (
	"context"
	"testing"
)

func TestCapabilityMatrixPerGroup(t *testing.T) {
	cases := []struct {
		group string
		want  []Capability
	}{
		{GroupAdministrator, []Capability{CapView, CapDownload, CapIssue, CapRevoke, CapUnrevoke, CapDelete, CapAdmin}},
		{GroupCertIssue, []Capability{CapView, CapDownload, CapIssue}},
		{GroupCertRevoke, []Capability{CapView, CapRevoke}},
		{GroupCertUnrevoke, []Capability{CapView, CapUnrevoke}},
		{GroupCertDelete, []Capability{CapView, CapDelete}},
		{GroupReadOnly, []Capability{CapView}},
	}
	for _, tt := range cases {
		got := CapabilitiesForGroups([]string{tt.group})
		if len(got) != len(tt.want) {
			t.Fatalf("%s 能力 = %v, want %v", tt.group, got, tt.want)
		}
		for i := range got {
			if got[i] != tt.want[i] {
				t.Fatalf("%s 能力 = %v, want %v", tt.group, got, tt.want)
			}
		}
	}
}

func TestCapabilitiesUnionAndUnknownGroups(t *testing.T) {
	got := CapabilitiesForGroups([]string{GroupCertIssue, GroupCertRevoke, "unknown-group"})
	want := []Capability{CapView, CapDownload, CapIssue, CapRevoke}
	if len(got) != len(want) {
		t.Fatalf("并集 = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("并集 = %v, want %v", got, want)
		}
	}
	if HasCapability(got, CapDelete) || HasCapability(got, CapAdmin) {
		t.Fatalf("cert-issue+cert-revoke 不应获得 delete/admin: %v", got)
	}
	if caps := CapabilitiesForGroups(nil); len(caps) != 0 {
		t.Fatalf("空组不应有权限: %v", caps)
	}
}

func TestCertProfileAuthorization(t *testing.T) {
	issueCaps := CapabilitiesForGroups([]string{GroupCertIssue})
	if !CanIssueProfile(issueCaps, CertProfileUser) {
		t.Fatal("cert-issue 必须能签发用户证书")
	}
	if CanIssueProfile(issueCaps, CertProfileServer) {
		t.Fatal("cert-issue 不得签发服务器证书")
	}
	if CanIssueProfile(issueCaps, CertProfileCA) {
		t.Fatal("cert-issue 不得签发 CA 证书")
	}
	adminCaps := CapabilitiesForGroups([]string{GroupAdministrator})
	for _, profile := range []CertProfile{CertProfileUser, CertProfileServer, CertProfileCA} {
		if !CanIssueProfile(adminCaps, profile) {
			t.Fatalf("administrator 必须能签发 %s", profile)
		}
	}
	readOnlyCaps := CapabilitiesForGroups([]string{GroupReadOnly})
	for _, profile := range []CertProfile{CertProfileUser, CertProfileServer, CertProfileCA} {
		if CanIssueProfile(readOnlyCaps, profile) {
			t.Fatalf("read-only 不得签发 %s", profile)
		}
	}
	if !ValidCertProfile(CertProfileUser) || ValidCertProfile(CertProfile("bogus")) {
		t.Fatal("profile 校验错误")
	}
}

func TestStoreCapabilitiesFollowGroups(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	testUser(t, store, "root2")
	user := testUser(t, store, "alice")

	caps, err := store.Capabilities(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !RequiresAdmin(caps) {
		t.Fatalf("administrator 应具备 admin 能力: %v", caps)
	}
	if _, err := store.SetUserGroups(ctx, user.ID, []string{GroupCertIssue, GroupCertDelete}); err != nil {
		t.Fatal(err)
	}
	caps, err = store.Capabilities(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !HasCapability(caps, CapIssue) || !HasCapability(caps, CapDelete) {
		t.Fatalf("cert-issue+cert-delete 能力不足: %v", caps)
	}
	if HasCapability(caps, CapAdmin) || HasCapability(caps, CapRevoke) {
		t.Fatalf("不应获得 admin/revoke: %v", caps)
	}
}
