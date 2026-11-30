// 本文件测试 neca schema v4 的迁移、主组/权利约束、会话版本与用户生命周期。
package necap

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

// testV2Statements 复刻 v1.7（schema v2）的历史结构，用于迁移与回滚演练。
var testV2Statements = []string{
	"ALTER TABLE totp_factors ADD COLUMN id TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE totp_factors ADD COLUMN label TEXT NOT NULL DEFAULT 'TOTP'",
	"UPDATE totp_factors SET id = lower(hex(randomblob(16))) WHERE id = ''",
	"CREATE UNIQUE INDEX IF NOT EXISTS idx_totp_factor_id ON totp_factors(id)",
	"ALTER TABLE passkey_credentials ADD COLUMN public_id TEXT NOT NULL DEFAULT ''",
	"UPDATE passkey_credentials SET public_id = lower(hex(randomblob(16))) WHERE public_id = ''",
	"CREATE UNIQUE INDEX IF NOT EXISTS idx_passkey_public_id ON passkey_credentials(public_id)",
}

// createV2Database 生成一个 schema v2 数据库并写入一个 v2 管理员。
func createV2Database(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(necapSchemaV1); err != nil {
		t.Fatalf("创建 v1 结构: %v", err)
	}
	for _, statement := range testV2Statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("应用 v2 结构: %v", err)
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("correct horse battery staple"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec("INSERT INTO users(id, username, password_hash, role, disabled, created_at) VALUES(?,?,?,?,0,?)", "legacy-admin", "admin", hash, "admin", now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO auth_policy(user_id, mode, updated_at) VALUES(?,?,?)", "legacy-admin", string(PolicyPassword), now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 2"); err != nil {
		t.Fatal(err)
	}
}

func storeVersion(t *testing.T, path string) int {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func TestSchemaV4MigrationAndRollbackBackup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "necap.db")
	createV2Database(t, dbPath)

	backupPath := filepath.Join(dir, "necap-v2-backup.db")
	raw, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backupPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := OpenStore(ctx, dbPath, testKey(t))
	if err != nil {
		t.Fatalf("v2→v4 迁移失败: %v", err)
	}
	defer store.Close()

	if got := storeVersion(t, dbPath); got != 4 {
		t.Fatalf("迁移后 user_version = %d, want 4", got)
	}
	user, err := store.UserByUsername(ctx, "admin")
	if err != nil || user == nil {
		t.Fatalf("迁移后用户丢失: user=%v err=%v", user, err)
	}
	if user.Status != UserStatusActive {
		t.Fatalf("迁移后 status = %q, want active", user.Status)
	}
	if !user.IsBuiltin {
		t.Fatal("v2 的 admin 应标记为内置管理员")
	}
	if user.SessionVersion != 1 {
		t.Fatalf("迁移后 session_version = %d, want 1（迁移必须失效旧会话）", user.SessionVersion)
	}
	groups, err := store.UserGroups(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0] != GroupAdministrator {
		t.Fatalf("迁移后用户组 = %v, want [administrator]", groups)
	}
	// 回滚演练：迁移前的备份仍是 v2，可被 v1.7 读取。
	if got := storeVersion(t, backupPath); got != 2 {
		t.Fatalf("回滚备份 user_version = %d, want 2", got)
	}
}

func TestUserRoleConstraints(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	testUser(t, store, "root2")
	user := testUser(t, store, "alice")

	groups, err := store.UserGroups(ctx, user.ID)
	if err != nil || len(groups) != 1 || groups[0] != GroupAdministrator {
		t.Fatalf("初始主组 = %v err=%v, want [administrator]", groups, err)
	}
	if _, err := store.SetUserRole(ctx, user.ID, GroupRead, nil); err != nil {
		t.Fatalf("设置 read 应成功: %v", err)
	}
	if _, err := store.SetUserRole(ctx, user.ID, GroupExecutor, []string{"issue", "download"}); err != nil {
		t.Fatalf("设置 executor 应成功: %v", err)
	}
	role, err := store.UserRole(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	rights, err := store.UserRights(ctx, user.ID)
	if err != nil || role != GroupExecutor || len(rights) != 2 || rights[0] != CapDownload || rights[1] != CapIssue {
		t.Fatalf("executor = %q %v err=%v", role, rights, err)
	}
	if _, err := store.SetUserRole(ctx, user.ID, "unknown", nil); err == nil {
		t.Fatal("未知主组应被拒绝")
	}
	if _, err := store.SetUserRole(ctx, user.ID, GroupExecutor, nil); err == nil {
		t.Fatal("executor 空权利应被拒绝")
	}
	if _, err := store.SetUserRole(ctx, user.ID, GroupRead, []string{"issue"}); err == nil {
		t.Fatal("read 带权利应被拒绝")
	}
	if _, err := store.SetUserRole(ctx, user.ID, GroupAdministrator, []string{"issue"}); err == nil {
		t.Fatal("administrator 带权利应被拒绝")
	}
}

func TestBuiltinAdminProtection(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	builtin := testUser(t, store, BuiltinAdminUsername)
	if !builtin.IsBuiltin {
		t.Fatal("用户名 admin 应标记为内置管理员")
	}
	if _, err := store.DisableUser(ctx, builtin.ID); err == nil {
		t.Fatal("内置管理员不可停用")
	}
	if _, err := store.SoftDeleteUser(ctx, builtin.ID); err == nil {
		t.Fatal("内置管理员不可软删除")
	}
	if _, err := store.SetUserRole(ctx, builtin.ID, GroupRead, nil); err == nil {
		t.Fatal("内置管理员不可移除 administrator 组")
	}
}

func TestLastAdministratorProtection(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	first := testUser(t, store, "ops-a")
	second := testUser(t, store, "ops-b")
	if admins, err := store.CountActiveAdministrators(ctx); err != nil || admins != 2 {
		t.Fatalf("管理员数量 = %d err=%v, want 2", admins, err)
	}
	if _, err := store.SetUserRole(ctx, first.ID, GroupExecutor, []string{"issue"}); err != nil {
		t.Fatalf("移除多余管理员应成功: %v", err)
	}
	if _, err := store.SetUserRole(ctx, second.ID, GroupExecutor, []string{"issue"}); err == nil {
		t.Fatal("不能移除最后一个管理员的 administrator 组")
	}
	if _, err := store.DisableUser(ctx, second.ID); err == nil {
		t.Fatal("不能停用最后一个管理员")
	}
	if _, err := store.SoftDeleteUser(ctx, second.ID); err == nil {
		t.Fatal("不能软删除最后一个管理员")
	}
}

func TestSessionVersionInvalidatesSessions(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	testUser(t, store, "root2")
	user := testUser(t, store, "bob")

	session, err := store.CreateSession(ctx, user.ID, time.Hour, "127.0.0.1", "test-agent")
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.ValidateSession(ctx, session.ID)
	if err != nil || got == nil || got.ID != user.ID {
		t.Fatalf("新会话应有效: got=%v err=%v", got, err)
	}
	if _, err := store.SetUserRole(ctx, user.ID, GroupExecutor, []string{"issue", "revoke"}); err != nil {
		t.Fatal(err)
	}
	if got, err := store.ValidateSession(ctx, session.ID); err != nil || got != nil {
		t.Fatalf("组变更后旧会话应失效: got=%v err=%v", got, err)
	}
}

func TestSessionExpiryAndRevoke(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	user := testUser(t, store, "carol")
	base := time.Now().UTC()
	store.now = func() time.Time { return base }
	session, err := store.CreateSession(ctx, user.ID, time.Minute, "", "")
	if err != nil {
		t.Fatal(err)
	}
	store.now = func() time.Time { return base.Add(2 * time.Minute) }
	if got, err := store.ValidateSession(ctx, session.ID); err != nil || got != nil {
		t.Fatalf("过期会话应失效: got=%v err=%v", got, err)
	}
	if _, err := store.RevokeAllSessions(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := store.ValidateSession(ctx, session.ID); err != nil || got != nil {
		t.Fatalf("吊销后会话应失效: got=%v err=%v", got, err)
	}
}

func TestSoftDeleteCooldownAndPurge(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	base := time.Now().UTC()
	store.now = func() time.Time { return base }
	hash, err := bcrypt.GenerateFromPassword([]byte("correct horse battery staple"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	viewer, err := store.CreateUser(ctx, "viewer", hash, "read-only")
	if err != nil {
		t.Fatal(err)
	}
	if groups, err := store.UserGroups(ctx, viewer.ID); err != nil || len(groups) != 1 || groups[0] != GroupRead {
		t.Fatalf("read-only 旧 role 应映射为 read: groups=%v err=%v", groups, err)
	}
	deleted, err := store.SoftDeleteUser(ctx, viewer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if deleted.Status != UserStatusDeleted || deleted.PurgeAfter == nil {
		t.Fatalf("软删除结果 = %+v", deleted)
	}
	if got, err := store.VerifyPassword(ctx, "viewer", "correct horse battery staple"); err != nil || got != nil {
		t.Fatalf("软删除用户不可登录: got=%v err=%v", got, err)
	}
	if err := store.PurgeUser(ctx, viewer.ID); err == nil {
		t.Fatal("冷却期未满不可 purge")
	}
	if _, err := store.RestoreUser(ctx, viewer.ID); err != nil {
		t.Fatalf("冷却期内应可恢复: %v", err)
	}
	if _, err := store.SoftDeleteUser(ctx, viewer.ID); err != nil {
		t.Fatal(err)
	}
	store.now = func() time.Time { return base.Add(SoftDeleteCooldown + time.Hour) }
	if err := store.PurgeUser(ctx, viewer.ID); err != nil {
		t.Fatalf("冷却期满应可 purge: %v", err)
	}
	gone, err := store.UserByID(ctx, viewer.ID)
	if err != nil || gone != nil {
		t.Fatalf("purge 后用户应不存在: user=%v err=%v", gone, err)
	}
}
