// 本文件实现 necap schema v4：单一主组、executor 权利、v3→v4 迁移与角色变更。
package necap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SetUserRole 替换用户主组与 executor 权利，并递增 session_version 使旧会话失效。
func (s *Store) SetUserRole(ctx context.Context, userID, role string, rights []string) (int64, error) {
	user, err := s.UserByID(ctx, userID)
	if err != nil {
		return 0, err
	}
	if user == nil {
		return 0, fmt.Errorf("用户不存在")
	}
	normalizedRole, err := NormalizeRole(role)
	if err != nil {
		return 0, err
	}
	caps, err := NormalizeExecutorRights(rights)
	if err != nil {
		return 0, err
	}
	if normalizedRole != GroupExecutor && len(caps) > 0 {
		return 0, fmt.Errorf("%s 组不能设置 executor 权利", normalizedRole)
	}
	if normalizedRole == GroupExecutor && len(caps) == 0 {
		return 0, fmt.Errorf("executor 至少需要一个权利")
	}
	if user.IsBuiltin && normalizedRole != GroupAdministrator {
		return 0, fmt.Errorf("内置管理员必须保留 administrator 组")
	}
	currentRole, err := s.UserRole(ctx, userID)
	if err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if currentRole == GroupAdministrator && normalizedRole != GroupAdministrator && user.Status == UserStatusActive {
		var admins int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users u JOIN user_groups g ON g.user_id = u.id WHERE g.group_id = ? AND u.status = ?", GroupAdministrator, string(UserStatusActive)).Scan(&admins); err != nil {
			return 0, err
		}
		if admins <= 1 {
			return 0, fmt.Errorf("不能移除最后一个管理员的 administrator 组")
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM user_groups WHERE user_id = ?", userID); err != nil {
		return 0, fmt.Errorf("清理用户主组: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM user_rights WHERE user_id = ?", userID); err != nil {
		return 0, fmt.Errorf("清理 executor 权利: %w", err)
	}
	grantedAt := s.now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, "INSERT INTO user_groups(user_id, group_id, granted_at) VALUES(?,?,?)", userID, normalizedRole, grantedAt); err != nil {
		return 0, fmt.Errorf("写入用户主组: %w", err)
	}
	for _, cap := range caps {
		if _, err := tx.ExecContext(ctx, "INSERT INTO user_rights(user_id, right_id, granted_at) VALUES(?,?,?)", userID, string(cap), grantedAt); err != nil {
			return 0, fmt.Errorf("写入 executor 权利: %w", err)
		}
	}
	legacyRole := ""
	if normalizedRole == GroupAdministrator {
		legacyRole = "admin"
	}
	if _, err := tx.ExecContext(ctx, "UPDATE users SET role = ? WHERE id = ?", legacyRole, userID); err != nil {
		return 0, err
	}
	version, err := bumpSessionVersionTx(ctx, tx, userID)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("提交用户主组: %w", err)
	}
	return version, nil
}

// UserRole 返回用户主组；异常/缺失时按 read 处理，避免无组用户被提升。
func (s *Store) UserRole(ctx context.Context, userID string) (string, error) {
	var role string
	err := s.db.QueryRowContext(ctx, "SELECT group_id FROM user_groups WHERE user_id = ?", userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return GroupRead, nil
	}
	if err != nil {
		return "", fmt.Errorf("读取用户主组: %w", err)
	}
	if role != GroupRead && role != GroupExecutor && role != GroupAdministrator {
		return GroupRead, nil
	}
	return role, nil
}

// UserRights 返回用户被授予的 executor 权利（稳定顺序）。
func (s *Store) UserRights(ctx context.Context, userID string) ([]Capability, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT right_id FROM user_rights WHERE user_id = ?", userID)
	if err != nil {
		return nil, fmt.Errorf("读取 executor 权利: %w", err)
	}
	defer rows.Close()
	granted := make(map[Capability]bool)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		granted[Capability(raw)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Capability, 0, len(granted))
	for _, cap := range executorRights {
		if granted[cap] {
			out = append(out, cap)
		}
	}
	return out, nil
}

// legacyGroupsToRole 把 v3 组或旧 API 组映射为主组与 executor 权利。
func legacyGroupsToRole(groups []string, legacyRole string, builtin bool) (string, []string) {
	hasAdmin := builtin || strings.TrimSpace(legacyRole) == "admin"
	granted := make(map[Capability]bool)
	for _, raw := range groups {
		switch strings.TrimSpace(raw) {
		case GroupAdministrator:
			hasAdmin = true
		case "cert-issue":
			granted[CapDownload] = true
			granted[CapIssue] = true
		case "cert-revoke":
			granted[CapRevoke] = true
		case "cert-unrevoke":
			granted[CapUnrevoke] = true
		case "cert-delete":
			granted[CapDelete] = true
		case GroupExecutor:
			// 旧 API 的 executor 没有权利信息，交由调用方补充。
		}
	}
	if hasAdmin {
		return GroupAdministrator, nil
	}
	out := make([]string, 0, len(granted))
	for _, cap := range executorRights {
		if granted[cap] {
			out = append(out, string(cap))
		}
	}
	if len(out) == 0 {
		return GroupRead, nil
	}
	return GroupExecutor, out
}

// migrateV4 把 v3 的扁平组迁移为主组 + executor 权利，并重建固定组定义。
func migrateV4(ctx context.Context, tx *sql.Tx, now time.Time) error {
	if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS user_rights ("+
		"user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE, "+
		"right_id TEXT NOT NULL, "+
		"granted_at TEXT NOT NULL, "+
		"PRIMARY KEY (user_id, right_id))"); err != nil {
		return fmt.Errorf("创建 user_rights: %w", err)
	}

	type legacyUser struct {
		id      string
		role    string
		builtin bool
		groups  []string
	}
	rows, err := tx.QueryContext(ctx, "SELECT id, role, is_builtin FROM users")
	if err != nil {
		return fmt.Errorf("读取 v3 用户: %w", err)
	}
	var users []legacyUser
	for rows.Next() {
		var item legacyUser
		var builtin int
		if err := rows.Scan(&item.id, &item.role, &builtin); err != nil {
			rows.Close()
			return err
		}
		item.builtin = builtin != 0
		users = append(users, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for i := range users {
		groupRows, err := tx.QueryContext(ctx, "SELECT group_id FROM user_groups WHERE user_id = ?", users[i].id)
		if err != nil {
			return fmt.Errorf("读取 v3 用户组: %w", err)
		}
		for groupRows.Next() {
			var group string
			if err := groupRows.Scan(&group); err != nil {
				groupRows.Close()
				return err
			}
			users[i].groups = append(users[i].groups, group)
		}
		if err := groupRows.Err(); err != nil {
			groupRows.Close()
			return err
		}
		groupRows.Close()
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM user_groups"); err != nil {
		return fmt.Errorf("清理 v3 用户组: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM groups"); err != nil {
		return fmt.Errorf("清理 v3 组定义: %w", err)
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	for _, group := range fixedGroupIDs {
		if _, err := tx.ExecContext(ctx, "INSERT INTO groups(id, name, description, created_at) VALUES(?,?,?,?)", group, group, FixedGroupDescription(group), stamp); err != nil {
			return fmt.Errorf("初始化 v4 固定组: %w", err)
		}
	}
	for _, user := range users {
		role, rights := legacyGroupsToRole(user.groups, user.role, user.builtin)
		if _, err := tx.ExecContext(ctx, "INSERT INTO user_groups(user_id, group_id, granted_at) VALUES(?,?,?)", user.id, role, stamp); err != nil {
			return fmt.Errorf("迁移用户主组: %w", err)
		}
		for _, right := range rights {
			if _, err := tx.ExecContext(ctx, "INSERT INTO user_rights(user_id, right_id, granted_at) VALUES(?,?,?)", user.id, right, stamp); err != nil {
				return fmt.Errorf("迁移 executor 权利: %w", err)
			}
		}
		legacyRole := ""
		if role == GroupAdministrator {
			legacyRole = "admin"
		}
		if _, err := tx.ExecContext(ctx, "UPDATE users SET role = ? WHERE id = ?", legacyRole, user.id); err != nil {
			return fmt.Errorf("更新用户角色字段: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE users SET session_version = session_version + 1"); err != nil {
		return fmt.Errorf("失效迁移前会话: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "CREATE UNIQUE INDEX IF NOT EXISTS idx_user_groups_user ON user_groups(user_id)"); err != nil {
		return fmt.Errorf("创建主组唯一索引: %w", err)
	}
	return nil
}
