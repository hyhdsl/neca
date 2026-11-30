// 本文件测试 v4 迁移映射与主组/权利约束。
package necap

import "testing"

func TestLegacyGroupsToRoleV4(t *testing.T) {
	cases := []struct {
		groups  []string
		role    string
		builtin bool
		want    string
		rights  []string
	}{
		{[]string{"administrator"}, "", false, GroupAdministrator, nil},
		{[]string{"cert-issue"}, "", false, GroupExecutor, []string{"download", "issue"}},
		{[]string{"cert-issue", "cert-revoke"}, "", false, GroupExecutor, []string{"download", "issue", "revoke"}},
		{[]string{"cert-delete"}, "", false, GroupExecutor, []string{"delete"}},
		{[]string{"read-only"}, "", false, GroupRead, nil},
		{nil, "admin", false, GroupAdministrator, nil},
		{[]string{"read-only"}, "admin", true, GroupAdministrator, nil},
	}
	for _, tt := range cases {
		role, rights := legacyGroupsToRole(tt.groups, tt.role, tt.builtin)
		if role != tt.want {
			t.Fatalf("%v/%q -> %q, want %q", tt.groups, tt.role, role, tt.want)
		}
		if len(rights) != len(tt.rights) {
			t.Fatalf("%v rights = %v, want %v", tt.groups, rights, tt.rights)
		}
		for i := range rights {
			if rights[i] != tt.rights[i] {
				t.Fatalf("%v rights = %v, want %v", tt.groups, rights, tt.rights)
			}
		}
	}
}

func TestExecutorRequiresRightAndWriteIsVirtual(t *testing.T) {
	if _, err := NormalizeRole(GroupWrite); err == nil {
		t.Fatal("write 不得作为主组")
	}
	if !IsWriteRole(GroupExecutor) || !IsWriteRole(GroupAdministrator) || IsWriteRole(GroupRead) {
		t.Fatal("write 派生判断错误")
	}
}
