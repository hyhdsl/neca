// 本文件实现 SQLite store 的打开、迁移与时间转换。
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/hyhdsl/neca/internal/lockfile"
	_ "modernc.org/sqlite"
)

// Store 是 neca 元数据数据库。
type Store struct {
	db *sql.DB
}

// Open 打开/创建数据库并执行迁移。
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("store.mkdir: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("store.open: %w", err)
	}
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, pragma := range []string{"PRAGMA busy_timeout=30000", "PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON"} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("store.pragma: %w", err)
		}
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(path, 0o600)
	}
	s := &Store{db: db}
	lock, err := lockfile.Acquire(path + ".migrate.lock")
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store.migrate_lock: %w", err)
	}
	defer lock.Close()
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close 关闭数据库。
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return fmt.Errorf("store.migrate: %w", err)
	}
	var version int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		return fmt.Errorf("store.migrate: %w", err)
	}
	if version < 1 {
		for _, stmt := range schemaV1 {
			if _, err := s.db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("store.migrate: %w", err)
			}
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, applied_at) VALUES(1, ?)`, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return fmt.Errorf("store.migrate: %w", err)
		}
	}
	if version < 2 {
		for _, stmt := range schemaV2 {
			if _, err := s.db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("store.migrate: %w", err)
			}
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, applied_at) VALUES(2, ?)`, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return fmt.Errorf("store.migrate: %w", err)
		}
	}
	if version < 3 {
		for _, stmt := range schemaV3 {
			if _, err := s.db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("store.migrate: %w", err)
			}
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, applied_at) VALUES(3, ?)`, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return fmt.Errorf("store.migrate: %w", err)
		}
	}
	if version < 4 {
		hasCred, err := s.hasTable(ctx, "credentials")
		if err != nil {
			return fmt.Errorf("store.migrate: %w", err)
		}
		if hasCred {
			hasCol, err := s.hasColumn(ctx, "credentials", "ca_fingerprint")
			if err != nil {
				return fmt.Errorf("store.migrate: %w", err)
			}
			if !hasCol {
				if _, err := s.db.ExecContext(ctx, `ALTER TABLE credentials ADD COLUMN ca_fingerprint TEXT`); err != nil {
					return fmt.Errorf("store.migrate: %w", err)
				}
			}
		}
		for _, stmt := range schemaV4 {
			if _, err := s.db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("store.migrate: %w", err)
			}
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, applied_at) VALUES(4, ?)`, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return fmt.Errorf("store.migrate: %w", err)
		}
	}
	if version < 5 {
		if has, err := s.hasTable(ctx, "ca_generations"); err != nil {
			return fmt.Errorf("store.migrate: %w", err)
		} else if has {
			for _, column := range []string{"activated_at", "retired_at"} {
				hasCol, err := s.hasColumn(ctx, "ca_generations", column)
				if err != nil {
					return fmt.Errorf("store.migrate: %w", err)
				}
				if !hasCol {
					if _, err := s.db.ExecContext(ctx, "ALTER TABLE ca_generations ADD COLUMN "+column+" TEXT"); err != nil {
						return fmt.Errorf("store.migrate: %w", err)
					}
				}
			}
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, applied_at) VALUES(5, ?)`, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return fmt.Errorf("store.migrate: %w", err)
		}
	}
	return nil
}

func (s *Store) hasTable(ctx context.Context, name string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) hasColumn(ctx context.Context, table, column string) (bool, error) {
	rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}

var schemaV4 = []string{
	`CREATE TABLE IF NOT EXISTS ca_generations (
		platform TEXT NOT NULL,
		generation INTEGER NOT NULL,
		dir TEXT NOT NULL,
		cert_path TEXT NOT NULL,
		key_path TEXT NOT NULL,
		config_path TEXT NOT NULL,
		index_file TEXT NOT NULL,
		serial_file TEXT NOT NULL,
		crlnumber_file TEXT NOT NULL,
		crl_file TEXT,
		fingerprint TEXT NOT NULL,
		subject TEXT,
		not_before TEXT,
		not_after TEXT,
		status TEXT NOT NULL,
		created_at TEXT NOT NULL,
		activated_at TEXT,
		retired_at TEXT,
		PRIMARY KEY(platform, generation),
		UNIQUE(platform, fingerprint)
	)`,
}

var schemaV1 = []string{
	`CREATE TABLE IF NOT EXISTS credentials (
		id TEXT PRIMARY KEY,
		platform TEXT NOT NULL,
		instance_id TEXT NOT NULL,
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		profile TEXT,
		serial TEXT,
		fingerprint TEXT,
		issuer TEXT,
		status TEXT NOT NULL,
		not_before TEXT,
		not_after TEXT,
		renewed_from TEXT,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(platform, instance_id, name)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_credentials_platform ON credentials(platform)`,
	`CREATE INDEX IF NOT EXISTS idx_credentials_status ON credentials(status)`,
	`CREATE TABLE IF NOT EXISTS artifacts (
		id TEXT PRIMARY KEY,
		credential_id TEXT NOT NULL REFERENCES credentials(id) ON DELETE CASCADE,
		instance_id TEXT,
		type TEXT NOT NULL,
		path TEXT NOT NULL,
		sha256 TEXT,
		mode TEXT,
		created_at TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_artifacts_credential ON artifacts(credential_id)`,
	`CREATE TABLE IF NOT EXISTS openvpn_clients (
		instance_id TEXT NOT NULL,
		cn TEXT NOT NULL,
		virtual_ip TEXT,
		bytes_rx INTEGER,
		bytes_tx INTEGER,
		connected_since TEXT,
		sampled_at TEXT NOT NULL,
		PRIMARY KEY(instance_id, cn)
	)`,
	`CREATE TABLE IF NOT EXISTS connections (
		instance_id TEXT NOT NULL,
		name TEXT NOT NULL,
		kind TEXT,
		local_ts TEXT,
		remote_ts TEXT,
		cert_ref TEXT,
		pool_ref TEXT,
		enabled INTEGER,
		updated_at TEXT NOT NULL,
		PRIMARY KEY(instance_id, name)
	)`,
	`CREATE TABLE IF NOT EXISTS pools (
		instance_id TEXT NOT NULL,
		name TEXT NOT NULL,
		cidr TEXT,
		updated_at TEXT NOT NULL,
		PRIMARY KEY(instance_id, name)
	)`,
	`CREATE TABLE IF NOT EXISTS crls (
		issuer TEXT PRIMARY KEY,
		path TEXT,
		sha256 TEXT,
		next_update TEXT,
		generated_at TEXT
	)`,
	`CREATE TABLE IF NOT EXISTS config_snapshots (
		instance_id TEXT NOT NULL,
		file TEXT NOT NULL,
		sha256 TEXT NOT NULL,
		parsed_at TEXT NOT NULL,
		PRIMARY KEY(instance_id, file)
	)`,
	`CREATE TABLE IF NOT EXISTS reload_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		instance_id TEXT NOT NULL,
		at TEXT NOT NULL,
		ok INTEGER NOT NULL,
		detail TEXT
	)`,
}

var schemaV3 = []string{
	`CREATE TABLE IF NOT EXISTS ca_authorities (
		platform TEXT PRIMARY KEY,
		cert_path TEXT NOT NULL,
		key_path TEXT NOT NULL,
		subject TEXT NOT NULL,
		fingerprint TEXT NOT NULL,
		not_before TEXT,
		not_after TEXT,
		adopted_at TEXT NOT NULL
	)`,
}

var schemaV2 = []string{
	`CREATE TABLE IF NOT EXISTS wg_peers (
		platform TEXT NOT NULL,
		interface TEXT NOT NULL,
		name TEXT NOT NULL,
		public_key TEXT NOT NULL,
		allowed_ip TEXT NOT NULL,
		status TEXT NOT NULL,
		created_at TEXT NOT NULL,
		revoked_at TEXT,
		PRIMARY KEY(platform, interface, name)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_wg_peers_interface ON wg_peers(platform, interface)`,
}

func ts(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

func parseTS(v sql.NullString) time.Time {
	if !v.Valid || v.String == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, v.String)
	if err != nil {
		return time.Time{}
	}
	return t
}
