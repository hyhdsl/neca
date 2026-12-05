// 本文件实现 CA 元数据的持久化。
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// CA 是已采用 CA 的元数据；不包含私钥内容。
type CA struct {
	Platform    string
	CertPath    string
	KeyPath     string
	Subject     string
	Fingerprint string
	NotBefore   time.Time
	NotAfter    time.Time
	AdoptedAt   time.Time
}

// SaveCA 插入或更新 CA 元数据。
func (s *Store) SaveCA(ctx context.Context, c CA) error {
	const stmt = `INSERT INTO ca_authorities(platform, cert_path, key_path, subject, fingerprint, not_before, not_after, adopted_at)
VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(platform) DO UPDATE SET
	cert_path=excluded.cert_path, key_path=excluded.key_path, subject=excluded.subject,
	fingerprint=excluded.fingerprint, not_before=excluded.not_before,
	not_after=excluded.not_after, adopted_at=excluded.adopted_at`
	if c.AdoptedAt.IsZero() {
		c.AdoptedAt = time.Now().UTC()
	}
	if _, err := s.db.ExecContext(ctx, stmt, c.Platform, c.CertPath, c.KeyPath, c.Subject,
		c.Fingerprint, ts(c.NotBefore), ts(c.NotAfter), c.AdoptedAt.UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("store.save_ca: %w", err)
	}
	return nil
}

// GetCA 读取 CA 元数据；不存在返回 sql.ErrNoRows。
func (s *Store) GetCA(ctx context.Context, platform string) (*CA, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT platform, cert_path, key_path, subject, fingerprint, not_before, not_after, adopted_at FROM ca_authorities WHERE platform=?`,
		platform)
	var c CA
	var nb, na, adopted sql.NullString
	if err := row.Scan(&c.Platform, &c.CertPath, &c.KeyPath, &c.Subject, &c.Fingerprint, &nb, &na, &adopted); err != nil {
		if err == sql.ErrNoRows {
			return nil, err
		}
		return nil, fmt.Errorf("store.get_ca: %w", err)
	}
	c.NotBefore = parseTS(nb)
	c.NotAfter = parseTS(na)
	if adopted.Valid {
		if t, err := time.Parse(time.RFC3339, adopted.String); err == nil {
			c.AdoptedAt = t
		}
	}
	return &c, nil
}
