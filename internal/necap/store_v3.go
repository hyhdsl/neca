// 本文件实现 neca schema v3 的固定组、用户生命周期、会话版本与服务端会话存储。
package necap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// UserStatus 是 schema v3 的用户状态机。
type UserStatus string

const (
	UserStatusActive    UserStatus = "active"
	UserStatusDisabled  UserStatus = "disabled"
	UserStatusDeleted   UserStatus = "deleted"
	UserStatusPermanent UserStatus = "permanent"
)

// v3 固定组；不可在运行时新增、改名或删除。
const (
	GroupAdministrator = "administrator"
	GroupCertIssue     = "cert-issue"
	GroupCertRevoke    = "cert-revoke"
	GroupCertUnrevoke  = "cert-unrevoke"
	GroupCertDelete    = "cert-delete"
	GroupReadOnly      = "read-only"
)

const (
	// SoftDeleteCooldown 是软删除用户保留可恢复状态的时长；期满由管理员手工 purge。
	SoftDeleteCooldown = 30 * 24 * time.Hour
	// BuiltinAdminUsername 是内置管理员用户名；内置管理员不可停用、删除或降级。
	BuiltinAdminUsername = "admin"
)

var fixedGroupIDs = []string{
	GroupAdministrator,
	GroupCertIssue,
	GroupCertRevoke,
	GroupCertUnrevoke,
	GroupCertDelete,
	GroupReadOnly,
}

var fixedGroupDescriptions = map[string]string{
	GroupAdministrator: "完整管理员：用户、组、配置与全部证书能力",
	GroupCertIssue:     "签发用户证书（含 VPN 客户端）、下载与打包",
	GroupCertRevoke:    "吊销证书",
	GroupCertUnrevoke:  "恢复吊销",
	GroupCertDelete:    "删除证书",
	GroupReadOnly:      "只读快速检查；与其他组互斥",
}

// FixedGroups 返回 v3 固定组 ID（稳定顺序）。
func FixedGroups() []string { return append([]string(nil), fixedGroupIDs...) }

// FixedGroupDescription 返回固定组的中文说明。
func FixedGroupDescription(name string) string { return fixedGroupDescriptions[name] }

// IsFixedGroup 判断名称是否属于 v3 固定组。
func IsFixedGroup(name string) bool {
	for _, id := range fixedGroupIDs {
		if id == name {
			return true
		}
	}
	return false
}

// ValidUserStatus 判断状态值是否合法。
func ValidUserStatus(status UserStatus) bool {
	switch status {
	case UserStatusActive, UserStatusDisabled, UserStatusDeleted, UserStatusPermanent:
		return true
	default:
		return false
	}
}

// Active 表示用户当前可以登录并持有权限。
func (u *User) Active() bool { return u != nil && u.Status == UserStatusActive }

// InGroup 表示用户是否属于指定组。
func (u *User) InGroup(groups []string, name string) bool {
	for _, g := range groups {
		if g == name {
			return true
		}
	}
	return false
}

func containsGroup(groups []string, name string) bool {
	for _, g := range groups {
		if g == name {
			return true
		}
	}
	return false
}

// normalizeGroups 去重并校验固定组与 read-only 互斥约束。
func normalizeGroups(groups []string) ([]string, error) {
	seen := make(map[string]bool, len(groups))
	out := make([]string, 0, len(groups))
	for _, raw := range groups {
		name := raw
		if !IsFixedGroup(name) {
			return nil, fmt.Errorf("未知用户组: %q", name)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("用户至少需要一个组")
	}
	if seen[GroupReadOnly] && len(out) > 1 {
		return nil, fmt.Errorf("read-only 组不能与其他组同时存在")
	}
	return out, nil
}

// UserGroups 返回用户所属组（按固定组顺序）。
func (s *Store) UserGroups(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT group_id FROM user_groups WHERE user_id = ?", userID)
	if err != nil {
		return nil, fmt.Errorf("读取用户组: %w", err)
	}
	defer rows.Close()
	assigned := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		assigned[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(assigned))
	for _, id := range fixedGroupIDs {
		if assigned[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

// userInGroup 判断用户是否属于指定组。
func (s *Store) userInGroup(ctx context.Context, userID, group string) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM user_groups WHERE user_id = ? AND group_id = ?", userID, group).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func bumpSessionVersionTx(ctx context.Context, tx *sql.Tx, userID string) (int64, error) {
	if _, err := tx.ExecContext(ctx, "UPDATE users SET session_version = session_version + 1 WHERE id = ?", userID); err != nil {
		return 0, fmt.Errorf("递增会话版本: %w", err)
	}
	var version int64
	if err := tx.QueryRowContext(ctx, "SELECT session_version FROM users WHERE id = ?", userID).Scan(&version); err != nil {
		return 0, err
	}
	return version, nil
}

// CountActiveAdministrators 统计处于 active 状态且属于 administrator 组的用户数。
func (s *Store) CountActiveAdministrators(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users u JOIN user_groups g ON g.user_id = u.id WHERE g.group_id = ? AND u.status = ?`, GroupAdministrator, string(UserStatusActive)).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("统计管理员: %w", err)
	}
	return count, nil
}

// SetUserGroups 校验并替换用户组，同时递增 session_version 使旧会话失效。
func (s *Store) SetUserGroups(ctx context.Context, userID string, groups []string) (int64, error) {
	user, err := s.UserByID(ctx, userID)
	if err != nil {
		return 0, err
	}
	if user == nil {
		return 0, fmt.Errorf("用户不存在")
	}
	normalized, err := normalizeGroups(groups)
	if err != nil {
		return 0, err
	}
	if user.IsBuiltin && !containsGroup(normalized, GroupAdministrator) {
		return 0, fmt.Errorf("内置管理员必须保留 administrator 组")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	current, err := userGroupsTx(ctx, tx, userID)
	if err != nil {
		return 0, err
	}
	droppingAdmin := containsGroup(current, GroupAdministrator) && !containsGroup(normalized, GroupAdministrator)
	if droppingAdmin && user.Status == UserStatusActive {
		var admins int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users u JOIN user_groups g ON g.user_id = u.id WHERE g.group_id = ? AND u.status = ?`, GroupAdministrator, string(UserStatusActive)).Scan(&admins); err != nil {
			return 0, err
		}
		if admins <= 1 {
			return 0, fmt.Errorf("不能移除最后一个管理员的 administrator 组")
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM user_groups WHERE user_id = ?", userID); err != nil {
		return 0, fmt.Errorf("清理用户组: %w", err)
	}
	grantedAt := s.now().UTC().Format(time.RFC3339Nano)
	for _, group := range normalized {
		if _, err := tx.ExecContext(ctx, "INSERT INTO user_groups(user_id, group_id, granted_at) VALUES(?,?,?)", userID, group, grantedAt); err != nil {
			return 0, fmt.Errorf("写入用户组: %w", err)
		}
	}
	role := ""
	if containsGroup(normalized, GroupAdministrator) {
		role = "admin"
	}
	if _, err := tx.ExecContext(ctx, "UPDATE users SET role = ? WHERE id = ?", role, userID); err != nil {
		return 0, err
	}
	version, err := bumpSessionVersionTx(ctx, tx, userID)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("提交用户组: %w", err)
	}
	return version, nil
}

func userGroupsTx(ctx context.Context, tx *sql.Tx, userID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, "SELECT group_id FROM user_groups WHERE user_id = ?", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SetUserStatus 变更用户状态；删除类状态会让旧会话立即失效。
func (s *Store) SetUserStatus(ctx context.Context, userID string, status UserStatus) (*User, error) {
	if !ValidUserStatus(status) {
		return nil, fmt.Errorf("非法用户状态: %q", status)
	}
	user, err := s.UserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, fmt.Errorf("用户不存在")
	}
	if user.IsBuiltin && status != UserStatusActive {
		return nil, fmt.Errorf("内置管理员不可停用、删除或永久停用")
	}
	if status != UserStatusActive && user.Status == UserStatusActive {
		inAdmin, err := s.userInGroup(ctx, userID, GroupAdministrator)
		if err != nil {
			return nil, err
		}
		if inAdmin {
			admins, err := s.CountActiveAdministrators(ctx)
			if err != nil {
				return nil, err
			}
			if admins <= 1 {
				return nil, fmt.Errorf("不能停用或删除最后一个管理员")
			}
		}
	}
	now := s.now().UTC()
	stamp := now.Format(time.RFC3339Nano)
	var disabled int
	var disabledAt, deletedAt, purgeAfter any
	switch status {
	case UserStatusActive:
		disabled = 0
	case UserStatusDisabled:
		disabled = 1
		disabledAt = stamp
	case UserStatusDeleted:
		disabled = 1
		disabledAt = stamp
		deletedAt = stamp
		purgeAfter = now.Add(SoftDeleteCooldown).Format(time.RFC3339Nano)
	case UserStatusPermanent:
		disabled = 1
		disabledAt = stamp
		deletedAt = stamp
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE users SET status = ?, disabled = ?, disabled_at = ?, deleted_at = ?, purge_after = ? WHERE id = ?", string(status), disabled, disabledAt, deletedAt, purgeAfter, userID); err != nil {
		return nil, fmt.Errorf("更新用户状态: %w", err)
	}
	if _, err := bumpSessionVersionTx(ctx, tx, userID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE sessions SET revoked_at_ms = ? WHERE user_id = ? AND revoked_at_ms IS NULL", now.UnixMilli(), userID); err != nil {
		return nil, fmt.Errorf("吊销用户会话: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交用户状态: %w", err)
	}
	return s.UserByID(ctx, userID)
}

// DisableUser 停用用户（可恢复）。
func (s *Store) DisableUser(ctx context.Context, userID string) (*User, error) {
	return s.SetUserStatus(ctx, userID, UserStatusDisabled)
}

// EnableUser 重新启用被停用的用户。
func (s *Store) EnableUser(ctx context.Context, userID string) (*User, error) {
	return s.SetUserStatus(ctx, userID, UserStatusActive)
}

// SoftDeleteUser 软删除用户并进入恢复冷却期。
func (s *Store) SoftDeleteUser(ctx context.Context, userID string) (*User, error) {
	return s.SetUserStatus(ctx, userID, UserStatusDeleted)
}

// RestoreUser 在冷却期内恢复被软删除的用户。
func (s *Store) RestoreUser(ctx context.Context, userID string) (*User, error) {
	return s.SetUserStatus(ctx, userID, UserStatusActive)
}

// PermanentDisableUser 永久停用用户；用户名不再复用。
func (s *Store) PermanentDisableUser(ctx context.Context, userID string) (*User, error) {
	return s.SetUserStatus(ctx, userID, UserStatusPermanent)
}

// PurgeUser 硬删除已软删除且冷却期满的用户；审计通过 userID 快照保留。
func (s *Store) PurgeUser(ctx context.Context, userID string) error {
	user, err := s.UserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("用户不存在")
	}
	if user.IsBuiltin {
		return fmt.Errorf("内置管理员不可删除")
	}
	if user.Status != UserStatusDeleted {
		return fmt.Errorf("只有软删除状态的用户可以被 purge")
	}
	if user.PurgeAfter == nil || s.now().UTC().Before(*user.PurgeAfter) {
		return fmt.Errorf("冷却期未满，不能 purge")
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", userID); err != nil {
		return fmt.Errorf("删除用户: %w", err)
	}
	return nil
}

// Session 是服务端会话记录；SessionVersion 必须与用户当前版本一致才有效。
type Session struct {
	ID             string
	UserID         string
	CreatedAt      time.Time
	ExpiresAt      time.Time
	SessionVersion int64
}

// CreateSession 为用户创建服务端会话。
func (s *Store) CreateSession(ctx context.Context, userID string, ttl time.Duration, clientIP, userAgent string) (*Session, error) {
	if ttl <= 0 {
		return nil, fmt.Errorf("会话有效期必须为正")
	}
	user, err := s.UserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil || !user.Active() {
		return nil, fmt.Errorf("用户不可用")
	}
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	expires := now.Add(ttl)
	if _, err := s.db.ExecContext(ctx, "INSERT INTO sessions(id, user_id, created_at_ms, last_seen_ms, expires_at_ms, session_version, client_ip, user_agent) VALUES(?,?,?,?,?,?,?,?)",
		id, userID, now.UnixMilli(), now.UnixMilli(), expires.UnixMilli(), user.SessionVersion, clientIP, userAgent); err != nil {
		return nil, fmt.Errorf("创建会话: %w", err)
	}
	return &Session{ID: id, UserID: userID, CreatedAt: now, ExpiresAt: expires, SessionVersion: user.SessionVersion}, nil
}

// ValidateSession 校验会话是否仍然有效；无效返回 nil。
func (s *Store) ValidateSession(ctx context.Context, sessionID string) (*User, error) {
	now := s.now().UTC().UnixMilli()
	var user User
	var disabled, builtin int
	var created string
	var deletedAt, purgeAfter sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT u.id, u.username, u.password_hash, u.role, u.disabled, u.created_at, u.status, u.display_name, u.is_builtin, u.session_version, u.deleted_at, u.purge_after
FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.id = ? AND s.revoked_at_ms IS NULL AND s.expires_at_ms > ? AND s.session_version = u.session_version AND u.status = ?`, sessionID, now, string(UserStatusActive)).
		Scan(&user.ID, &user.Username, &user.PasswordHash, &user.Role, &disabled, &created, &user.Status, &user.DisplayName, &builtin, &user.SessionVersion, &deletedAt, &purgeAfter)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	user.Disabled = disabled != 0
	user.IsBuiltin = builtin != 0
	user.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return &user, nil
}

// TouchSession 刷新会话最后活动时间。
func (s *Store) TouchSession(ctx context.Context, sessionID string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE sessions SET last_seen_ms = ? WHERE id = ? AND revoked_at_ms IS NULL", s.now().UTC().UnixMilli(), sessionID)
	return err
}

// RevokeSession 吊销单个会话。
func (s *Store) RevokeSession(ctx context.Context, sessionID string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE sessions SET revoked_at_ms = ? WHERE id = ? AND revoked_at_ms IS NULL", s.now().UTC().UnixMilli(), sessionID)
	return err
}

// RevokeAllSessions 吊销用户全部会话并返回受影响行数。
func (s *Store) RevokeAllSessions(ctx context.Context, userID string) (int64, error) {
	result, err := s.db.ExecContext(ctx, "UPDATE sessions SET revoked_at_ms = ? WHERE user_id = ? AND revoked_at_ms IS NULL", s.now().UTC().UnixMilli(), userID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Capabilities 返回用户由固定组推导出的能力集合。
func (s *Store) Capabilities(ctx context.Context, userID string) ([]Capability, error) {
	groups, err := s.UserGroups(ctx, userID)
	if err != nil {
		return nil, err
	}
	return CapabilitiesForGroups(groups), nil
}

// ListUsers 返回全部用户（含软删除），按创建时间排序，供管理 API 使用。
func (s *Store) ListUsers(ctx context.Context) ([]*User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+userSelectColumns+" FROM users ORDER BY created_at, id")
	if err != nil {
		return nil, fmt.Errorf("读取用户列表: %w", err)
	}
	defer rows.Close()
	var users []*User
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		if user != nil {
			users = append(users, user)
		}
	}
	return users, rows.Err()
}

// rowScanner 抽象 sql.Row 与 sql.Rows 的 Scan，便于复用用户行解析。
type rowScanner interface {
	Scan(dest ...any) error
}

// scanUser 解析一行业用户记录；无行时返回 nil。
func scanUser(scanner rowScanner) (*User, error) {
	var user User
	var disabled, builtin int
	var created string
	var deletedAt, purgeAfter sql.NullString
	if err := scanner.Scan(&user.ID, &user.Username, &user.PasswordHash, &user.Role, &disabled, &created, &user.Status, &user.DisplayName, &builtin, &user.SessionVersion, &deletedAt, &purgeAfter); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	user.Disabled = disabled != 0
	user.IsBuiltin = builtin != 0
	user.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if deletedAt.Valid {
		if parsed, err := time.Parse(time.RFC3339Nano, deletedAt.String); err == nil {
			user.DeletedAt = &parsed
		}
	}
	if purgeAfter.Valid {
		if parsed, err := time.Parse(time.RFC3339Nano, purgeAfter.String); err == nil {
			user.PurgeAfter = &parsed
		}
	}
	return &user, nil
}
