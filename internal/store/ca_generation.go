// 本文件实现多代 CA 的元数据存储。
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// CAGeneration 是一代 CA 的元数据；不包含私钥内容。
type CAGeneration struct {
	Platform      string
	Generation    int
	Dir           string
	CertPath      string
	KeyPath       string
	ConfigPath    string
	IndexFile     string
	SerialFile    string
	CRLNumberFile string
	CRLFile       string
	Fingerprint   string
	Subject       string
	NotBefore     time.Time
	NotAfter      time.Time
	Status        string
	CreatedAt     time.Time
	ActivatedAt   time.Time
	RetiredAt     time.Time
}

const caGenerationColumns = `platform, generation, dir, cert_path, key_path, config_path, index_file, serial_file, crlnumber_file, crl_file, fingerprint, subject, not_before, not_after, status, created_at, activated_at, retired_at`

// SaveCAGeneration 插入或更新一代 CA。
func (s *Store) SaveCAGeneration(ctx context.Context, g CAGeneration) error {
	if g.CreatedAt.IsZero() {
		g.CreatedAt = time.Now().UTC()
	}
	const stmt = `INSERT INTO ca_generations(platform, generation, dir, cert_path, key_path, config_path, index_file, serial_file, crlnumber_file, crl_file, fingerprint, subject, not_before, not_after, status, created_at, activated_at, retired_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(platform, generation) DO UPDATE SET
	dir=excluded.dir, cert_path=excluded.cert_path, key_path=excluded.key_path,
	config_path=excluded.config_path, index_file=excluded.index_file,
	serial_file=excluded.serial_file, crlnumber_file=excluded.crlnumber_file,
	crl_file=excluded.crl_file, fingerprint=excluded.fingerprint,
	subject=excluded.subject, not_before=excluded.not_before,
	not_after=excluded.not_after, status=excluded.status,
		activated_at=excluded.activated_at, retired_at=excluded.retired_at`
	_, err := s.db.ExecContext(ctx, stmt, g.Platform, g.Generation, g.Dir, g.CertPath, g.KeyPath,
		g.ConfigPath, g.IndexFile, g.SerialFile, g.CRLNumberFile, nullStr(g.CRLFile), g.Fingerprint,
		nullStr(g.Subject), ts(g.NotBefore), ts(g.NotAfter), g.Status, g.CreatedAt.UTC().Format(time.RFC3339),
		ts(g.ActivatedAt), ts(g.RetiredAt))
	if err != nil {
		return fmt.Errorf("store.save_ca_generation: %w", err)
	}
	return nil
}

// GetCAGeneration 读取指定代 CA。
func (s *Store) GetCAGeneration(ctx context.Context, platform string, generation int) (*CAGeneration, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+caGenerationColumns+` FROM ca_generations WHERE platform=? AND generation=?`, platform, generation)
	return scanCAGeneration(row)
}

// ListCAGenerations 列出一个平台的所有 CA 代。
func (s *Store) ListCAGenerations(ctx context.Context, platform string) ([]CAGeneration, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+caGenerationColumns+` FROM ca_generations WHERE platform=? ORDER BY generation`, platform)
	if err != nil {
		return nil, fmt.Errorf("store.list_ca_generations: %w", err)
	}
	defer rows.Close()
	var out []CAGeneration
	for rows.Next() {
		g, err := scanCAGeneration(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// FindCAGenerationByFingerprint 按 CA 指纹查找代。
func (s *Store) FindCAGenerationByFingerprint(ctx context.Context, platform, fingerprint string) (*CAGeneration, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+caGenerationColumns+` FROM ca_generations WHERE platform=? AND fingerprint=?`, platform, fingerprint)
	return scanCAGeneration(row)
}

// NextCAGeneration 返回下一个可用的代数。
func (s *Store) NextCAGeneration(ctx context.Context, platform string) (int, error) {
	var max sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT MAX(generation) FROM ca_generations WHERE platform=?`, platform).Scan(&max); err != nil {
		return 0, fmt.Errorf("store.next_ca_generation: %w", err)
	}
	if !max.Valid {
		return 1, nil
	}
	return int(max.Int64) + 1, nil
}

// ActivateCAGeneration marks the prepared generation active and older active generations retiring.
func (s *Store) ActivateCAGeneration(ctx context.Context, platform string, generation int, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store.activate_ca_generation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`UPDATE ca_generations SET status='retiring' WHERE platform=? AND status='active' AND generation<>?`,
		platform, generation); err != nil {
		return fmt.Errorf("store.activate_ca_generation: %w", err)
	}
	res, err := tx.ExecContext(ctx,
		`UPDATE ca_generations SET status='active', activated_at=? WHERE platform=? AND generation=? AND status='prepared'`,
		at.UTC().Format(time.RFC3339), platform, generation)
	if err != nil {
		return fmt.Errorf("store.activate_ca_generation: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store.activate_ca_generation: %w", err)
	}
	if n != 1 {
		return fmt.Errorf("store.activate_ca_generation: generation is not prepared")
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store.activate_ca_generation: %w", err)
	}
	return nil
}

// RetireCAGeneration marks a non-active generation retired; it never deletes key material.
func (s *Store) RetireCAGeneration(ctx context.Context, platform string, generation int, at time.Time) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE ca_generations SET status='retired', retired_at=? WHERE platform=? AND generation=? AND status IN ('prepared','retiring')`,
		at.UTC().Format(time.RFC3339), platform, generation)
	if err != nil {
		return fmt.Errorf("store.retire_ca_generation: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store.retire_ca_generation: %w", err)
	}
	if n != 1 {
		return fmt.Errorf("store.retire_ca_generation: generation is active or not retirable")
	}
	return nil
}

func scanCAGeneration(row scanner) (*CAGeneration, error) {
	var g CAGeneration
	var crl, subject, nb, na, activated, retired sql.NullString
	var created string
	if err := row.Scan(&g.Platform, &g.Generation, &g.Dir, &g.CertPath, &g.KeyPath, &g.ConfigPath,
		&g.IndexFile, &g.SerialFile, &g.CRLNumberFile, &crl, &g.Fingerprint, &subject, &nb, &na, &g.Status, &created, &activated, &retired); err != nil {
		return nil, err
	}
	g.CRLFile = crl.String
	g.Subject = subject.String
	g.NotBefore = parseTS(nb)
	g.NotAfter = parseTS(na)
	g.ActivatedAt = parseTS(activated)
	g.RetiredAt = parseTS(retired)
	if t, err := time.Parse(time.RFC3339, created); err == nil {
		g.CreatedAt = t
	}
	return &g, nil
}

func nullStr(v string) any {
	if v == "" {
		return nil
	}
	return v
}
