// 本文件测试 v1→v2 迁移。
package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateV1ToV2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES(1, '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version int
	if err := s.db.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 5 {
		t.Fatalf("version = %d", version)
	}
	for _, column := range []string{"activated_at", "retired_at"} {
		has, err := s.hasColumn(t.Context(), "ca_generations", column)
		if err != nil || !has {
			t.Fatalf("ca_generations.%s missing: %v", column, err)
		}
	}
	for _, table := range []string{"wg_peers", "ca_authorities", "ca_generations"} {
		var name string
		if err := s.db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name); err != nil {
			t.Fatalf("%s missing: %v", table, err)
		}
	}
}
