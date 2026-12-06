// 本文件提供独立 web.db 的 SQLite schema、Argon2id 密码与 Passkey 元数据操作。
// web.db 与 core 的 neca.db 完全分离；这里不触碰证书、私钥或 CA 数据。
package webauth

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
	_ "modernc.org/sqlite"
)

const (
	AuthModePassword        = "password"
	AuthModePasswordPasskey = "password-passkey"
	AuthModePasskeyOnly     = "passkey-only"
	passwordAlgo            = "argon2id"
	argonTime               = 3
	argonMemory             = 64 * 1024
	argonThreads            = 4
	argonKeyLen             = 32
	passwordSaltLen         = 16
)

var (
	ErrPasswordTooWeak = errors.New("password must be at least 12 characters")
	ErrInvalidMode     = errors.New("invalid auth mode")
	ErrNoPasskey       = errors.New("at least one passkey is required")
	ErrLastPasskey     = errors.New("last passkey cannot be removed while 2FA is enabled")
	ErrUserMissing     = errors.New("admin user is not configured")
	ErrInvalidPassword = errors.New("invalid credentials")
)

// User 是单管理员账户的公开视图。
type User struct {
	Username   string
	AuthMode   string
	UserHandle []byte
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Passkey 是认证后管理页可显示的 Passkey 元数据。
type Passkey struct {
	ID        string
	Label     string
	CreatedAt time.Time
}

// Store 是 web.db 的连接封装。
type Store struct {
	db   *sql.DB
	path string
}

// Open 打开或创建 web.db，并执行 schema 初始化。
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("auth db path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create auth db dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open auth db: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000; PRAGMA journal_mode = WAL; PRAGMA foreign_keys = ON;"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("configure auth db: %w", err)
	}
	store := &Store{db: db, path: path}
	if err := store.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := os.Chmod(path, 0600); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("secure auth db: %w", err)
	}
	return store, nil
}

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	username TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	password_algo TEXT NOT NULL,
	auth_mode TEXT NOT NULL CHECK (auth_mode IN ('password','password-passkey','passkey-only')),
	user_handle BLOB NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS passkeys (
	id TEXT PRIMARY KEY,
	credential_id BLOB NOT NULL UNIQUE,
	credential_json TEXT NOT NULL,
	rp_id TEXT NOT NULL,
	label TEXT NOT NULL,
	sign_count INTEGER NOT NULL DEFAULT 0,
	transports TEXT NOT NULL DEFAULT '',
	backup_eligible INTEGER NOT NULL DEFAULT 0,
	backup_state INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
`)
	if err != nil {
		return fmt.Errorf("migrate auth db: %w", err)
	}
	return nil
}

// Close 关闭数据库。
func (s *Store) Close() error { return s.db.Close() }

// Path 返回数据库路径。
func (s *Store) Path() string { return s.path }

// SetPassword 创建或更新单管理员密码，保留已有认证模式与 userHandle。
func (s *Store) SetPassword(username, password string) error {
	if len(password) < 12 {
		return ErrPasswordTooWeak
	}
	if strings.TrimSpace(username) == "" {
		username = "admin"
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var existing int64
	err = tx.QueryRow("SELECT id FROM users WHERE id = 1").Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		handle, err := randomBytes(32)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO users (id, username, password_hash, password_algo, auth_mode, user_handle, created_at, updated_at)
			VALUES (1, ?, ?, ?, ?, ?, ?, ?)`, username, hash, passwordAlgo, AuthModePassword, handle, now, now)
		if err != nil {
			return fmt.Errorf("insert admin: %w", err)
		}
	} else if err != nil {
		return err
	} else {
		_, err = tx.Exec("UPDATE users SET password_hash = ?, password_algo = ?, updated_at = ? WHERE id = 1", hash, passwordAlgo, now)
		if err != nil {
			return fmt.Errorf("update admin password: %w", err)
		}
	}
	return tx.Commit()
}

// GetUser 返回管理员公开信息；未初始化时返回 ErrUserMissing。
func (s *Store) GetUser() (User, error) {
	var u User
	var created, updated string
	var handle []byte
	err := s.db.QueryRow("SELECT username, auth_mode, user_handle, created_at, updated_at FROM users WHERE id = 1").
		Scan(&u.Username, &u.AuthMode, &handle, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserMissing
	}
	if err != nil {
		return User{}, err
	}
	u.UserHandle = handle
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	u.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return u, nil
}

// VerifyPassword 校验管理员密码并返回用户。
func (s *Store) VerifyPassword(password string) (User, error) {
	var hash string
	var u User
	var handle []byte
	var created, updated string
	err := s.db.QueryRow("SELECT username, password_hash, auth_mode, user_handle, created_at, updated_at FROM users WHERE id = 1").
		Scan(&u.Username, &hash, &u.AuthMode, &handle, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserMissing
	}
	if err != nil {
		return User{}, err
	}
	if !VerifyPasswordHash(password, hash) {
		return User{}, ErrInvalidPassword
	}
	u.UserHandle = handle
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	u.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return u, nil
}

// SetAuthMode 更新认证模式；非 password 模式至少需要一个 Passkey。
func (s *Store) SetAuthMode(mode string) error {
	if mode != AuthModePassword && mode != AuthModePasswordPasskey && mode != AuthModePasskeyOnly {
		return ErrInvalidMode
	}
	count, err := s.PasskeyCount()
	if err != nil {
		return err
	}
	if mode != AuthModePassword && count == 0 {
		return ErrNoPasskey
	}
	res, err := s.db.Exec("UPDATE users SET auth_mode = ?, updated_at = ? WHERE id = 1", mode, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrUserMissing
	}
	return nil
}

// PasskeyCount 返回已注册 Passkey 数量。
func (s *Store) PasskeyCount() (int, error) {
	var n int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM passkeys").Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// ListPasskeys 返回认证后可展示的 Passkey 元数据，不返回公钥内容。
func (s *Store) ListPasskeys() ([]Passkey, error) {
	rows, err := s.db.Query("SELECT id, label, created_at FROM passkeys ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Passkey
	for rows.Next() {
		var p Passkey
		var created string
		if err := rows.Scan(&p.ID, &p.Label, &created); err != nil {
			return nil, err
		}
		p.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, p)
	}
	return out, rows.Err()
}

// RemovePasskey 删除 Passkey；2FA 开启或 passkey-only 时拒绝删除最后一个。
func (s *Store) RemovePasskey(id string) error {
	user, err := s.GetUser()
	if err != nil {
		return err
	}
	count, err := s.PasskeyCount()
	if err != nil {
		return err
	}
	if user.AuthMode != AuthModePassword && count <= 1 {
		return ErrLastPasskey
	}
	res, err := s.db.Exec("DELETE FROM passkeys WHERE id = ?", id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// HashPassword 使用 Argon2id 生成 PHC 字符串。
func HashPassword(password string) (string, error) {
	salt, err := randomBytes(passwordSaltLen)
	if err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPasswordHash 校验 Argon2id PHC 字符串。
func VerifyPasswordHash(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var memory uint32
	var iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}
