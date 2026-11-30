// 本文件实现 necap 的 SQLite 存储、schema 迁移和用户/策略基础操作。
package necap

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

const CurrentStoreVersion = 4

// PolicyMode 是密码之外的第二因素策略；密码始终是第一阶段。
type PolicyMode string

const (
	PolicyPassword PolicyMode = "password"
	PolicyTOTP     PolicyMode = "totp"
	PolicyPasskey  PolicyMode = "passkey"
	PolicyAny      PolicyMode = "any"
)

// User 是 necap 的用户记录；PasswordHash 为 bcrypt。
// Role/Disabled 是 v2 遗留字段，v3 以 Status 与固定组为准。
type User struct {
	ID             string
	Username       string
	PasswordHash   []byte
	Role           string
	Disabled       bool
	CreatedAt      time.Time
	Status         UserStatus
	DisplayName    string
	IsBuiltin      bool
	SessionVersion int64
	DeletedAt      *time.Time
	PurgeAfter     *time.Time
}

// userSelectColumns 是读取用户时的固定列顺序；新增列必须同步。
const userSelectColumns = "id, username, password_hash, role, disabled, created_at, status, display_name, is_builtin, session_version, deleted_at, purge_after"

// Store 封装 necap SQLite 数据库和 TOTP 主密钥。
type Store struct {
	db  *sql.DB
	key []byte
	now func() time.Time
}

// OpenStore 打开/创建 SQLite 数据库、执行迁移并收紧文件权限。
func OpenStore(ctx context.Context, dbPath string, key []byte) (*Store, error) {
	if len(key) != masterKeySize {
		return nil, fmt.Errorf("主密钥长度必须为 %d 字节", masterKeySize)
	}
	dbPath = strings.TrimSpace(dbPath)
	if dbPath == "" || !filepath.IsAbs(dbPath) {
		return nil, fmt.Errorf("necap 数据库路径必须是绝对路径")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("创建 necap 数据库目录: %w", err)
	}
	if err := os.Chmod(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("设置 necap 数据库目录权限: %w", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("打开 necap 数据库: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接 necap 数据库: %w", err)
	}
	for _, pragma := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
	} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("设置 necap 数据库 %s: %w", pragma, err)
		}
	}
	store := &Store{db: db, key: append([]byte(nil), key...), now: time.Now}
	if err := store.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	for _, path := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		if _, err := os.Stat(path); err == nil {
			if err := os.Chmod(path, 0o600); err != nil {
				db.Close()
				return nil, fmt.Errorf("收紧 necap 数据库权限 %s: %w", path, err)
			}
		}
	}
	return store, nil
}

func (s *Store) migrate(ctx context.Context) error {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("读取 necap schema 版本: %w", err)
	}
	if version > CurrentStoreVersion {
		return fmt.Errorf("necap 数据库 schemaVersion=%d 高于当前支持的 %d", version, CurrentStoreVersion)
	}
	if version == CurrentStoreVersion {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开始 necap 迁移: %w", err)
	}
	defer tx.Rollback()
	if version < 1 {
		if _, err := tx.ExecContext(ctx, necapSchemaV1); err != nil {
			return fmt.Errorf("创建 necap schema v1: %w", err)
		}
	}
	if version < 2 {
		for _, statement := range []string{
			"ALTER TABLE totp_factors ADD COLUMN id TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE totp_factors ADD COLUMN label TEXT NOT NULL DEFAULT 'TOTP'",
			"UPDATE totp_factors SET id = lower(hex(randomblob(16))) WHERE id = ''",
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_totp_factor_id ON totp_factors(id)",
			"ALTER TABLE passkey_credentials ADD COLUMN public_id TEXT NOT NULL DEFAULT ''",
			"UPDATE passkey_credentials SET public_id = lower(hex(randomblob(16))) WHERE public_id = ''",
			"CREATE UNIQUE INDEX IF NOT EXISTS idx_passkey_public_id ON passkey_credentials(public_id)",
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("迁移 necap schema v2: %w", err)
			}
		}
	}
	if version < 3 {
		for _, statement := range necapSchemaV3Statements {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("迁移 necap schema v3: %w", err)
			}
		}
		stamp := s.now().UTC().Format(time.RFC3339Nano)
		for _, group := range fixedGroupIDs {
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO groups(id, name, description, created_at) VALUES(?,?,?,?)", group, group, FixedGroupDescription(group), stamp); err != nil {
				return fmt.Errorf("初始化固定组: %w", err)
			}
		}
		// v2 是单管理员模型：既有用户全部回填为 administrator。
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO user_groups(user_id, group_id, granted_at) SELECT id, ?, created_at FROM users", GroupAdministrator); err != nil {
			return fmt.Errorf("回填用户组: %w", err)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE users SET is_builtin = 1 WHERE username = ?", BuiltinAdminUsername); err != nil {
			return fmt.Errorf("标记内置管理员: %w", err)
		}
		var builtinCount int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE is_builtin = 1").Scan(&builtinCount); err != nil {
			return err
		}
		if builtinCount == 0 {
			if _, err := tx.ExecContext(ctx, "UPDATE users SET is_builtin = 1 WHERE id = (SELECT id FROM users ORDER BY created_at, id LIMIT 1)"); err != nil {
				return fmt.Errorf("标记内置管理员: %w", err)
			}
		}
	}
	if version < 4 {
		if err := migrateV4(ctx, tx, s.now().UTC()); err != nil {
			return fmt.Errorf("迁移 necap schema v4: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", CurrentStoreVersion)); err != nil {
		return fmt.Errorf("写入 necap schema 版本: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交 necap 迁移: %w", err)
	}
	return nil
}

const necapSchemaV1 = `
CREATE TABLE IF NOT EXISTS users (
	id            TEXT PRIMARY KEY,
	username      TEXT NOT NULL UNIQUE,
	password_hash BLOB NOT NULL,
	role          TEXT NOT NULL DEFAULT 'admin',
	disabled      INTEGER NOT NULL DEFAULT 0,
	created_at    TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS auth_policy (
	user_id    TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	mode       TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS totp_factors (
	user_id            TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	secret_ciphertext  BLOB NOT NULL,
	digits             INTEGER NOT NULL,
	period             INTEGER NOT NULL,
	algorithm          TEXT NOT NULL,
	last_counter       INTEGER NOT NULL DEFAULT 0,
	confirmed          INTEGER NOT NULL DEFAULT 0,
	created_at         TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS webauthn_users (
	rp_id     TEXT NOT NULL,
	user_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	handle    BLOB NOT NULL,
	created_at TEXT NOT NULL,
	PRIMARY KEY (rp_id, user_id),
	UNIQUE (rp_id, handle)
);
CREATE TABLE IF NOT EXISTS passkey_credentials (
	id              BLOB PRIMARY KEY,
	rp_id           TEXT NOT NULL,
	user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	credential_json BLOB NOT NULL,
	label           TEXT NOT NULL,
	created_at      TEXT NOT NULL,
	last_used_at    TEXT
);
CREATE INDEX IF NOT EXISTS idx_passkey_user ON passkey_credentials(user_id, rp_id);
CREATE TABLE IF NOT EXISTS recovery_codes (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	hash       BLOB NOT NULL,
	used       INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	used_at    TEXT
);
CREATE INDEX IF NOT EXISTS idx_recovery_user_unused ON recovery_codes(user_id, used);
`

// necapSchemaV3Statements 是 v2→v3 的结构迁移；固定组与用户组回填在 migrate 中完成。
var necapSchemaV3Statements = []string{
	"ALTER TABLE users ADD COLUMN status TEXT NOT NULL DEFAULT 'active'",
	"ALTER TABLE users ADD COLUMN display_name TEXT NOT NULL DEFAULT ''",
	"ALTER TABLE users ADD COLUMN is_builtin INTEGER NOT NULL DEFAULT 0",
	"ALTER TABLE users ADD COLUMN session_version INTEGER NOT NULL DEFAULT 0",
	"ALTER TABLE users ADD COLUMN disabled_at TEXT",
	"ALTER TABLE users ADD COLUMN deleted_at TEXT",
	"ALTER TABLE users ADD COLUMN purge_after TEXT",
	"UPDATE users SET status = 'disabled' WHERE disabled <> 0",
	"CREATE TABLE IF NOT EXISTS groups (" +
		"id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE, description TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)",
	"CREATE TABLE IF NOT EXISTS user_groups (" +
		"user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE, " +
		"group_id TEXT NOT NULL REFERENCES groups(id) ON DELETE CASCADE, " +
		"granted_at TEXT NOT NULL, PRIMARY KEY (user_id, group_id))",
	"CREATE INDEX IF NOT EXISTS idx_user_groups_group ON user_groups(group_id)",
	"CREATE TABLE IF NOT EXISTS sessions (" +
		"id TEXT PRIMARY KEY, " +
		"user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE, " +
		"created_at_ms INTEGER NOT NULL, " +
		"last_seen_ms INTEGER NOT NULL, " +
		"expires_at_ms INTEGER NOT NULL, " +
		"session_version INTEGER NOT NULL, " +
		"revoked_at_ms INTEGER, " +
		"client_ip TEXT NOT NULL DEFAULT '', " +
		"user_agent TEXT NOT NULL DEFAULT '')",
	"CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id, revoked_at_ms)",
}

func (s *Store) Close() error { return s.db.Close() }

// CreateUser 创建用户并默认使用仅密码策略；passwordHash 必须是 bcrypt 哈希。
func (s *Store) CreateUser(ctx context.Context, username string, passwordHash []byte, role string) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" || len(passwordHash) == 0 {
		return nil, fmt.Errorf("用户名和密码哈希不能为空")
	}
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	group := GroupRead
	var rights []Capability
	legacyRole := ""
	switch strings.TrimSpace(role) {
	case "", "read-only", GroupRead:
		group = GroupRead
	case "admin", GroupAdministrator:
		group = GroupAdministrator
		legacyRole = "admin"
	case "cert-issue":
		group = GroupExecutor
		rights = []Capability{CapDownload, CapIssue}
	case "cert-revoke":
		group = GroupExecutor
		rights = []Capability{CapRevoke}
	case "cert-unrevoke":
		group = GroupExecutor
		rights = []Capability{CapUnrevoke}
	case "cert-delete":
		group = GroupExecutor
		rights = []Capability{CapDelete}
	case GroupExecutor:
		return nil, fmt.Errorf("创建 executor 用户必须指定权利")
	default:
		return nil, fmt.Errorf("未知用户组: %q", role)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO users(id, username, password_hash, role, disabled, created_at) VALUES(?,?,?,?,0,?)", id, username, passwordHash, legacyRole, now.Format(time.RFC3339Nano)); err != nil {
		return nil, fmt.Errorf("创建 necap 用户: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO auth_policy(user_id, mode, updated_at) VALUES(?,?,?)", id, string(PolicyPassword), now.Format(time.RFC3339Nano)); err != nil {
		return nil, fmt.Errorf("创建 necap 策略: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO user_groups(user_id, group_id, granted_at) VALUES(?,?,?)", id, group, now.Format(time.RFC3339Nano)); err != nil {
		return nil, fmt.Errorf("设置 necap 用户组: %w", err)
	}
	for _, right := range rights {
		if _, err := tx.ExecContext(ctx, "INSERT INTO user_rights(user_id, right_id, granted_at) VALUES(?,?,?)", id, string(right), now.Format(time.RFC3339Nano)); err != nil {
			return nil, fmt.Errorf("设置 necap 执行者权利: %w", err)
		}
	}
	if username == BuiltinAdminUsername {
		if _, err := tx.ExecContext(ctx, "UPDATE users SET is_builtin = 1 WHERE id = ?", id); err != nil {
			return nil, fmt.Errorf("标记内置管理员: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交 necap 用户: %w", err)
	}
	return s.UserByID(ctx, id)
}

func (s *Store) UserByUsername(ctx context.Context, username string) (*User, error) {
	return s.queryUser(ctx, "SELECT "+userSelectColumns+" FROM users WHERE username = ?", strings.TrimSpace(username))
}

func (s *Store) UserByID(ctx context.Context, id string) (*User, error) {
	return s.queryUser(ctx, "SELECT "+userSelectColumns+" FROM users WHERE id = ?", id)
}

func (s *Store) queryUser(ctx context.Context, query, value string) (*User, error) {
	return scanUser(s.db.QueryRowContext(ctx, query, value))
}

func (s *Store) SetPasswordHash(ctx context.Context, userID string, passwordHash []byte) error {
	if len(passwordHash) == 0 {
		return fmt.Errorf("密码哈希不能为空")
	}
	result, err := s.db.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, userID)
	if err != nil {
		return err
	}
	changed, _ := result.RowsAffected()
	if changed == 0 {
		return fmt.Errorf("用户不存在")
	}
	return nil
}

// VerifyPassword 校验启用用户的 bcrypt 密码；未知用户返回 nil。
func (s *Store) VerifyPassword(ctx context.Context, username, password string) (*User, error) {
	user, err := s.UserByUsername(ctx, username)
	if err != nil || user == nil || !user.Active() {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword(user.PasswordHash, []byte(password)) != nil {
		return nil, nil
	}
	return user, nil
}

func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) SetPolicy(ctx context.Context, userID string, mode PolicyMode) error {
	if !validPolicy(mode) {
		return fmt.Errorf("非法 necap 策略: %q", mode)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO auth_policy(user_id, mode, updated_at) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET mode=excluded.mode, updated_at=excluded.updated_at", userID, string(mode), s.now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return nil
}

func (s *Store) Policy(ctx context.Context, userID string) (PolicyMode, error) {
	var mode string
	err := s.db.QueryRowContext(ctx, "SELECT mode FROM auth_policy WHERE user_id = ?", userID).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return PolicyPassword, nil
	}
	if err != nil {
		return "", err
	}
	if !validPolicy(PolicyMode(mode)) {
		return "", fmt.Errorf("数据库中存在非法策略: %q", mode)
	}
	return PolicyMode(mode), nil
}

func validPolicy(mode PolicyMode) bool {
	switch mode {
	case PolicyPassword, PolicyTOTP, PolicyPasskey, PolicyAny:
		return true
	default:
		return false
	}
}

func randomID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
