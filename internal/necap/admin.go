// 本文件实现 necap v2 管理 API：服务端会话鉴权、用户/组查询与组/状态变更。
package necap

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// SessionHeader 是 Web/CLI 传递 necap 服务端会话的请求头。
const SessionHeader = "X-Neca-Session"

var (
	// ErrNoSession 表示请求未携带有效会话。
	ErrNoSession = errors.New("缺少有效会话")
	// ErrForbidden 表示已登录但能力不足。
	ErrForbidden = errors.New("权限不足")
)

// Store 返回管理 API 使用的存储。
func (s *Server) store() *Store { return s.auth.store }

// StartSession 为已完成的登录创建服务端会话并返回令牌。
func (s *Server) StartSession(ctx context.Context, r *http.Request, userID string) (string, error) {
	ttl := s.auth.cfg.SessionDuration
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	session, err := s.store().CreateSession(ctx, userID, ttl, remoteHost(r), r.UserAgent())
	if err != nil {
		return "", err
	}
	return session.ID, nil
}

// attachSession 在登录完成后把服务端会话令牌写入结果；失败不阻断登录，由调用方降级为无会话。
func (s *Server) attachSession(ctx context.Context, r *http.Request, result *AuthResult) {
	if result == nil {
		return
	}
	if token, err := s.StartSession(ctx, r, result.UserID); err == nil {
		result.SessionToken = token
	}
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return host
}

type actor struct {
	User *User
	Caps []Capability
}

func (s *Server) resolveActor(r *http.Request) (*actor, error) {
	token := strings.TrimSpace(r.Header.Get(SessionHeader))
	if token == "" {
		return nil, ErrNoSession
	}
	user, err := s.store().ValidateSession(r.Context(), token)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrNoSession
	}
	caps, err := s.store().Capabilities(r.Context(), user.ID)
	if err != nil {
		return nil, err
	}
	return &actor{User: user, Caps: caps}, nil
}

// requireActor 解析会话；失败时直接写 401/500。
func (s *Server) requireActor(w http.ResponseWriter, r *http.Request) (*actor, bool) {
	act, err := s.resolveActor(r)
	if err != nil {
		if errors.Is(err, ErrNoSession) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthenticated", "message": ErrNoSession.Error()})
			return nil, false
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": err.Error()})
		return nil, false
	}
	return act, true
}

// requireAdmin 在 requireActor 基础上要求 admin 能力。
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (*actor, bool) {
	act, ok := s.requireActor(w, r)
	if !ok {
		return nil, false
	}
	if !HasCapability(act.Caps, CapAdmin) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "forbidden", "message": ErrForbidden.Error()})
		return nil, false
	}
	return act, true
}

// requireEditUser 要求用户/组管理能力（仅 administrator）。
func (s *Server) requireEditUser(w http.ResponseWriter, r *http.Request) (*actor, bool) {
	act, ok := s.requireActor(w, r)
	if !ok {
		return nil, false
	}
	if !HasCapability(act.Caps, CapEditUser) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "forbidden", "message": ErrForbidden.Error()})
		return nil, false
	}
	return act, true
}

func (s *Server) handleAdminWhoami(w http.ResponseWriter, r *http.Request) {
	act, ok := s.requireActor(w, r)
	if !ok {
		return
	}
	role, err := s.store().UserRole(r.Context(), act.User.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": err.Error()})
		return
	}
	rights, err := s.store().UserRights(r.Context(), act.User.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"userId":         act.User.ID,
		"username":       act.User.Username,
		"displayName":    act.User.DisplayName,
		"isBuiltin":      act.User.IsBuiltin,
		"sessionVersion": act.User.SessionVersion,
		"role":           role,
		"groups":         []string{role},
		"executorRights": rights,
		"write":          IsWriteRole(role),
		"capabilities":   act.Caps,
	})
}

type adminGroupInfo struct {
	ID           string       `json:"id"`
	Description  string       `json:"description"`
	Assignable   bool         `json:"assignable"`
	Virtual      bool         `json:"virtual"`
	Capabilities []Capability `json:"capabilities"`
}

func (s *Server) handleAdminGroups(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireEditUser(w, r); !ok {
		return
	}
	groups := []adminGroupInfo{
		{ID: GroupRead, Description: FixedGroupDescription(GroupRead), Assignable: true, Capabilities: CapabilitiesForRole(GroupRead, nil)},
		{ID: GroupExecutor, Description: FixedGroupDescription(GroupExecutor), Assignable: true, Capabilities: CapabilitiesForRole(GroupExecutor, ExecutorRights())},
		{ID: GroupAdministrator, Description: FixedGroupDescription(GroupAdministrator), Assignable: true, Capabilities: CapabilitiesForRole(GroupAdministrator, nil)},
		{ID: GroupWrite, Description: "派生组：executor 与 administrator，不可分配", Assignable: false, Virtual: true, Capabilities: []Capability{}},
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

type adminUserInfo struct {
	ID             string       `json:"id"`
	Username       string       `json:"username"`
	DisplayName    string       `json:"displayName"`
	Status         string       `json:"status"`
	IsBuiltin      bool         `json:"isBuiltin"`
	SessionVersion int64        `json:"sessionVersion"`
	Role           string       `json:"role"`
	Groups         []string     `json:"groups"`
	ExecutorRights []Capability `json:"executorRights"`
	Write          bool         `json:"write"`
}

func (s *Server) userInfo(ctx context.Context, user *User) (*adminUserInfo, error) {
	role, err := s.store().UserRole(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	rights, err := s.store().UserRights(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	return &adminUserInfo{
		ID:             user.ID,
		Username:       user.Username,
		DisplayName:    user.DisplayName,
		Status:         string(user.Status),
		IsBuiltin:      user.IsBuiltin,
		SessionVersion: user.SessionVersion,
		Role:           role,
		Groups:         []string{role},
		ExecutorRights: rights,
		Write:          IsWriteRole(role),
	}, nil
}

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireEditUser(w, r); !ok {
		return
	}
	users, err := s.store().ListUsers(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": err.Error()})
		return
	}
	items := make([]*adminUserInfo, 0, len(users))
	for _, user := range users {
		info, err := s.userInfo(r.Context(), user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": err.Error()})
			return
		}
		items = append(items, info)
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": items})
}

type adminCreateUserRequest struct {
	Username string   `json:"username"`
	Password string   `json:"password"`
	Role     string   `json:"role"`
	Rights   []string `json:"rights"`
	Groups   []string `json:"groups"`
}

func resolveAdminRole(reqRole string, reqRights, reqGroups []string) (string, []string, error) {
	if strings.TrimSpace(reqRole) != "" {
		role, err := NormalizeRole(reqRole)
		if err != nil {
			return "", nil, err
		}
		caps, err := NormalizeExecutorRights(reqRights)
		if err != nil {
			return "", nil, err
		}
		if role != GroupExecutor && len(caps) > 0 {
			return "", nil, errors.New("只有 executor 可以设置 executor 权利")
		}
		if role == GroupExecutor && len(caps) == 0 {
			return "", nil, errors.New("executor 至少需要一个权利")
		}
		rights := make([]string, 0, len(caps))
		for _, cap := range caps {
			rights = append(rights, string(cap))
		}
		return role, rights, nil
	}
	if len(reqGroups) > 0 {
		role, rights := legacyGroupsToRole(reqGroups, "", false)
		if role == GroupExecutor && len(rights) == 0 {
			return "", nil, errors.New("executor 至少需要一个权利")
		}
		return role, rights, nil
	}
	return "", nil, errors.New("必须指定 role 或 groups")
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireEditUser(w, r); !ok {
		return
	}
	var req adminCreateUserRequest
	if !decodeBody(w, r, &req) {
		return
	}
	username := strings.TrimSpace(req.Username)
	if len(username) < 3 || len(username) > 64 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "message": "用户名长度必须为 3-64"})
		return
	}
	if len(req.Password) < 8 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "message": "密码至少 8 个字符"})
		return
	}
	role, rights, err := resolveAdminRole(req.Role, req.Rights, req.Groups)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_role", "message": err.Error()})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": err.Error()})
		return
	}
	user, err := s.store().CreateUser(r.Context(), username, hash, GroupRead)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "create_failed", "message": err.Error()})
		return
	}
	version, err := s.store().SetUserRole(r.Context(), user.ID, role, rights)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_role", "message": err.Error()})
		return
	}
	updated, err := s.store().UserByID(r.Context(), user.ID)
	if err != nil || updated == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": "创建后读取用户失败"})
		return
	}
	info, err := s.userInfo(r.Context(), updated)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": info, "sessionVersion": version})
}

type adminSetRoleRequest struct {
	UserID string   `json:"userId"`
	Role   string   `json:"role"`
	Rights []string `json:"rights"`
	Groups []string `json:"groups"`
}

func (s *Server) handleAdminSetRole(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireEditUser(w, r); !ok {
		return
	}
	var req adminSetRoleRequest
	if !decodeBody(w, r, &req) {
		return
	}
	role, rights, err := resolveAdminRole(req.Role, req.Rights, req.Groups)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_role", "message": err.Error()})
		return
	}
	version, err := s.store().SetUserRole(r.Context(), strings.TrimSpace(req.UserID), role, rights)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_role", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessionVersion": version})
}

type adminSetStatusRequest struct {
	UserID string `json:"userId"`
	Status string `json:"status"`
}

func (s *Server) handleAdminSetStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireEditUser(w, r); !ok {
		return
	}
	var req adminSetStatusRequest
	if !decodeBody(w, r, &req) {
		return
	}
	user, err := s.store().SetUserStatus(r.Context(), strings.TrimSpace(req.UserID), UserStatus(strings.TrimSpace(req.Status)))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_status", "message": err.Error()})
		return
	}
	info, err := s.userInfo(r.Context(), user)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal_error", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": info})
}
