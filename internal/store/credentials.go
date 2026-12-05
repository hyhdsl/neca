// 本文件实现凭据与产物的存取。
package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/hyhdsl/neca/internal/credential"
)

const saveCredentialSQL = `
INSERT INTO credentials(
	id, platform, instance_id, name, kind, profile, serial, fingerprint, issuer, ca_fingerprint,
	status, not_before, not_after, renewed_from, created_at, updated_at
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
	platform=excluded.platform, instance_id=excluded.instance_id, name=excluded.name,
	kind=excluded.kind, profile=excluded.profile, serial=excluded.serial,
	fingerprint=excluded.fingerprint, issuer=excluded.issuer, ca_fingerprint=excluded.ca_fingerprint, status=excluded.status,
	not_before=excluded.not_before, not_after=excluded.not_after,
	renewed_from=excluded.renewed_from, updated_at=excluded.updated_at`

// SaveCredential 插入或更新凭据。
func (s *Store) SaveCredential(ctx context.Context, c credential.Credential) error {
	now := time.Now().UTC()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	if err := c.Validate(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, saveCredentialSQL,
		c.ID, c.Platform, c.InstanceID, c.Name, string(c.Kind), c.Profile, c.Serial,
		c.Fingerprint, c.Issuer, c.CAFingerprint, string(c.Status), ts(c.NotBefore), ts(c.NotAfter),
		c.RenewedFrom, c.CreatedAt.UTC().Format(time.RFC3339), c.UpdatedAt.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("store.save_credential: %w", err)
	}
	return nil
}

// BackfillCAFingerprint 为平台上尚未关联 CA 指纹的活动凭据回填指纹。
// 导入的凭据不参与回填，避免把外部证书错误归到当前 CA。
func (s *Store) BackfillCAFingerprint(ctx context.Context, platform, fingerprint string) (int64, error) {
	if fingerprint == "" {
		return 0, nil
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE credentials
SET ca_fingerprint=?, updated_at=?
WHERE platform=? AND status=? AND (ca_fingerprint IS NULL OR ca_fingerprint='')
  AND COALESCE(profile,'') <> 'imported'`,
		fingerprint, time.Now().UTC().Format(time.RFC3339), platform, string(credential.StatusActive))
	if err != nil {
		return 0, fmt.Errorf("store.backfill_ca_fingerprint: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store.backfill_ca_fingerprint: %w", err)
	}
	return n, nil
}

const credentialColumns = `
id, platform, instance_id, name, kind, profile, serial, fingerprint, issuer, ca_fingerprint,
status, not_before, not_after, renewed_from, created_at, updated_at`

// FindCredentialByName 按平台与名称查找凭据；不存在返回 sql.ErrNoRows。
func (s *Store) FindCredentialByName(ctx context.Context, platform, name string) (*credential.Credential, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+credentialColumns+` FROM credentials WHERE platform=? AND name=?`, platform, name)
	return scanCredential(row)
}

// GetCredential 按 ID 读取凭据；不存在返回 sql.ErrNoRows。
func (s *Store) GetCredential(ctx context.Context, id string) (*credential.Credential, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+credentialColumns+` FROM credentials WHERE id=?`, id)
	return scanCredential(row)
}

// ListCredentials 列出凭据；platform 为空时列出全部。
func (s *Store) ListCredentials(ctx context.Context, platform string) ([]credential.Credential, error) {
	var rows *sql.Rows
	var err error
	if platform == "" {
		rows, err = s.db.QueryContext(ctx, `SELECT `+credentialColumns+` FROM credentials ORDER BY platform, name`)
	} else {
		rows, err = s.db.QueryContext(ctx, `SELECT `+credentialColumns+` FROM credentials WHERE platform=? ORDER BY name`, platform)
	}
	if err != nil {
		return nil, fmt.Errorf("store.list_credentials: %w", err)
	}
	defer rows.Close()
	var out []credential.Credential
	for rows.Next() {
		c, err := scanCredential(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanCredential(row scanner) (*credential.Credential, error) {
	var c credential.Credential
	var profile, serial, fingerprint, issuer, caFingerprint, renewed, nb, na sql.NullString
	var created, updated string
	err := row.Scan(&c.ID, &c.Platform, &c.InstanceID, &c.Name, &c.Kind, &profile, &serial,
		&fingerprint, &issuer, &caFingerprint, &c.Status, &nb, &na, &renewed, &created, &updated)
	if err != nil {
		return nil, err
	}
	c.Profile = profile.String
	c.Serial = serial.String
	c.Fingerprint = fingerprint.String
	c.Issuer = issuer.String
	c.CAFingerprint = caFingerprint.String
	c.RenewedFrom = renewed.String
	c.NotBefore = parseTS(nb)
	c.NotAfter = parseTS(na)
	if t, err := time.Parse(time.RFC3339, created); err == nil {
		c.CreatedAt = t
	}
	if t, err := time.Parse(time.RFC3339, updated); err == nil {
		c.UpdatedAt = t
	}
	return &c, nil
}

const saveArtifactSQL = `
INSERT INTO artifacts(id, credential_id, instance_id, type, path, sha256, mode, created_at)
VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
	credential_id=excluded.credential_id, instance_id=excluded.instance_id,
	type=excluded.type, path=excluded.path, sha256=excluded.sha256, mode=excluded.mode`

// SaveArtifact 插入或更新产物索引。
func (s *Store) SaveArtifact(ctx context.Context, a credential.Artifact) error {
	if err := a.Validate(); err != nil {
		return err
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, saveArtifactSQL, a.ID, a.CredentialID, a.InstanceID,
		a.Type, a.Path, a.SHA256, a.Mode, a.CreatedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("store.save_artifact: %w", err)
	}
	return nil
}

// ListArtifacts 列出一条凭据的产物。
func (s *Store) ListArtifacts(ctx context.Context, credentialID string) ([]credential.Artifact, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, credential_id, instance_id, type, path, sha256, mode, created_at FROM artifacts WHERE credential_id=? ORDER BY id`, credentialID)
	if err != nil {
		return nil, fmt.Errorf("store.list_artifacts: %w", err)
	}
	defer rows.Close()
	var out []credential.Artifact
	for rows.Next() {
		var a credential.Artifact
		var instance, sha, mode sql.NullString
		var created string
		if err := rows.Scan(&a.ID, &a.CredentialID, &instance, &a.Type, &a.Path, &sha, &mode, &created); err != nil {
			return nil, err
		}
		a.InstanceID = instance.String
		a.SHA256 = sha.String
		a.Mode = mode.String
		if t, err := time.Parse(time.RFC3339, created); err == nil {
			a.CreatedAt = t
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
