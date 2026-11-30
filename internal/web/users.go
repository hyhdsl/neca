// 本文件实现 Web 用户与组管理页；管理请求经 helper 代理调用 necap 管理 API。
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var errNeCapAdminUnavailable = errors.New("necap 管理 API 不可用")

// necapAdminUser 是 /v1/admin/users 返回的用户摘要（不含任何凭据）。
type necapAdminUser struct {
	ID             string   `json:"id"`
	Username       string   `json:"username"`
	DisplayName    string   `json:"displayName"`
	Status         string   `json:"status"`
	IsBuiltin      bool     `json:"isBuiltin"`
	SessionVersion int64    `json:"sessionVersion"`
	Role           string   `json:"role"`
	Groups         []string `json:"groups"`
	ExecutorRights []string `json:"executorRights"`
	Write          bool     `json:"write"`
}

// necapAdminGroup 是固定组的标识与说明。
type necapAdminGroup struct {
	ID           string   `json:"id"`
	Description  string   `json:"description"`
	Assignable   bool     `json:"assignable"`
	Virtual      bool     `json:"virtual"`
	Capabilities []string `json:"capabilities"`
}

type necapAdminUsersResponse struct {
	Users []necapAdminUser `json:"users"`
}

type necapAdminGroupsResponse struct {
	Groups []necapAdminGroup `json:"groups"`
}

// necapAdminToken 返回当前 Web 会话保存的 necap 令牌；令牌只存在服务端。
func (s *Server) necapAdminToken(r *http.Request) (string, bool) {
	claims, ok := sessionClaimsFrom(r.Context())
	if !ok {
		return "", false
	}
	record, ok := s.sessionAuthz(claims.ID)
	if !ok || record.Token == "" {
		return "", false
	}
	return record.Token, true
}

// necapAdminCall 调用需要 admin 能力的 necap 管理 API 并解析响应体。
func (s *Server) necapAdminCall(ctx context.Context, path, token string, payload any, out any) error {
	if s.helperClient == nil {
		return errNeCapAdminUnavailable
	}
	status, body, err := s.helperClient.NeCapSession(ctx, path, payload, token)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("necap 返回 HTTP %d", status)
	}
	if out != nil && len(body) > 0 {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("解析 necap 响应: %w", err)
		}
	}
	return nil
}

func usersNoticeKey(code string) string {
	switch strings.TrimSpace(code) {
	case "create", "created":
		return "web.users.notice_created"
	case "groups", "role":
		return "web.users.notice_groups"
	case "status":
		return "web.users.notice_status"
	default:
		return ""
	}
}

func (s *Server) handleSettingsUsers(w http.ResponseWriter, r *http.Request) {
	if !s.necapEnabled {
		s.renderError(w, r, http.StatusNotFound, s.translatorFor(r).T("web.users.necap_required"))
		return
	}
	token, ok := s.necapAdminToken(r)
	if !ok {
		s.renderError(w, r, http.StatusForbidden, s.translatorFor(r).T("web.users.session_unavailable"))
		return
	}
	var users necapAdminUsersResponse
	if err := s.necapAdminCall(r.Context(), "/v1/admin/users", token, map[string]any{}, &users); err != nil {
		s.renderError(w, r, http.StatusBadGateway, err.Error())
		return
	}
	var groups necapAdminGroupsResponse
	if err := s.necapAdminCall(r.Context(), "/v1/admin/groups", token, map[string]any{}, &groups); err != nil {
		s.renderError(w, r, http.StatusBadGateway, err.Error())
		return
	}
	data := pageData{
		TitleKey: "web.users.title", Nav: "settings-users",
		NeCapUsers: users.Users, NeCapGroups: groups.Groups,
		Writable: s.writable(r.Context()), ReadOnly: s.readOnly(), HelperAvailable: s.helperAvailable(r),
	}
	if key := usersNoticeKey(r.URL.Query().Get("notice")); key != "" {
		data.Notice = s.translatorFor(r).T(key)
	}
	s.render(w, r, "settings_users", data)
}

// handleSettingsUserMutation 统一处理用户创建/组变更/状态变更的表单校验。
func (s *Server) handleSettingsUserMutation(w http.ResponseWriter, r *http.Request, action string, build func(r *http.Request) (map[string]any, error)) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !s.validCSRF(r) {
		s.renderError(w, r, http.StatusForbidden, s.translatorFor(r).T("web.users.csrf"))
		return
	}
	token, ok := s.necapAdminToken(r)
	if !ok {
		s.renderError(w, r, http.StatusForbidden, s.translatorFor(r).T("web.users.session_unavailable"))
		return
	}
	payload, err := build(r)
	if err != nil {
		s.renderError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.necapAdminCall(r.Context(), action, token, payload, nil); err != nil {
		s.renderError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	http.Redirect(w, r, "/settings/users?notice="+strings.TrimPrefix(strings.TrimPrefix(action, "/v1/admin/users/"), ""), http.StatusSeeOther)
}

func (s *Server) handleSettingsUserCreate(w http.ResponseWriter, r *http.Request) {
	s.handleSettingsUserMutation(w, r, "/v1/admin/users/create", func(r *http.Request) (map[string]any, error) {
		username := strings.TrimSpace(r.FormValue("username"))
		password := r.FormValue("password")
		role := strings.TrimSpace(r.FormValue("role"))
		rights := r.Form["rights"]
		if username == "" || len(password) < 8 || role == "" {
			return nil, errors.New(s.translatorFor(r).T("web.users.create_invalid"))
		}
		return map[string]any{"username": username, "password": password, "role": role, "rights": rights}, nil
	})
}

func (s *Server) handleSettingsUserGroups(w http.ResponseWriter, r *http.Request) {
	s.handleSettingsUserMutation(w, r, "/v1/admin/users/role", func(r *http.Request) (map[string]any, error) {
		userID := strings.TrimSpace(r.FormValue("userId"))
		role := strings.TrimSpace(r.FormValue("role"))
		rights := r.Form["rights"]
		if userID == "" || role == "" {
			return nil, errors.New(s.translatorFor(r).T("web.users.groups_invalid"))
		}
		return map[string]any{"userId": userID, "role": role, "rights": rights}, nil
	})
}

func (s *Server) handleSettingsUserStatus(w http.ResponseWriter, r *http.Request) {
	s.handleSettingsUserMutation(w, r, "/v1/admin/users/status", func(r *http.Request) (map[string]any, error) {
		userID := strings.TrimSpace(r.FormValue("userId"))
		status := strings.TrimSpace(r.FormValue("status"))
		if userID == "" || status == "" {
			return nil, errors.New(s.translatorFor(r).T("web.users.status_invalid"))
		}
		return map[string]any{"userId": userID, "status": status}, nil
	})
}
