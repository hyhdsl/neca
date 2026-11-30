// 作用：校验 helper 允许的 necap 管理路径，防止 Web 用户管理页因白名单缺失返回 502。
package helper

import "testing"

func TestNeCapAllowedAdminPaths(t *testing.T) {
	for _, path := range []string{
		"/v1/admin/whoami",
		"/v1/admin/users",
		"/v1/admin/groups",
		"/v1/admin/users/create",
		"/v1/admin/users/groups",
		"/v1/admin/users/status",
	} {
		if !necapAllowedPaths[path] {
			t.Errorf("缺少管理路径白名单: %s", path)
		}
	}
	if necapAllowedPaths["/v1/admin/users/delete"] {
		t.Error("未实现的删除路径不应被放行")
	}
}
