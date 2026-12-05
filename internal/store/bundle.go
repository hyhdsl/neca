// 本文件实现签发与吊销的原子存储操作。
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/hyhdsl/neca/internal/credential"
)

const saveWGPeerSQL = `INSERT INTO wg_peers(platform, interface, name, public_key, allowed_ip, status, created_at, revoked_at)
VALUES(?,?,?,?,?,?,?,?)
ON CONFLICT(platform, interface, name) DO UPDATE SET
	public_key=excluded.public_key, allowed_ip=excluded.allowed_ip,
	status=excluded.status, revoked_at=excluded.revoked_at`

// SaveIssueBundle 原子写入凭据、产物与可选 peer。
func (s *Store) SaveIssueBundle(ctx context.Context, c credential.Credential, arts []credential.Artifact, peer *WGPeer) error {
	now := time.Now().UTC()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	c.UpdatedAt = now
	if err := c.Validate(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store.issue_bundle: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, saveCredentialSQL,
		c.ID, c.Platform, c.InstanceID, c.Name, string(c.Kind), c.Profile, c.Serial,
		c.Fingerprint, c.Issuer, c.CAFingerprint, string(c.Status), ts(c.NotBefore), ts(c.NotAfter),
		c.RenewedFrom, c.CreatedAt.UTC().Format(time.RFC3339), c.UpdatedAt.UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("store.issue_bundle: %w", err)
	}
	for _, a := range arts {
		if err := a.Validate(); err != nil {
			return err
		}
		if a.CreatedAt.IsZero() {
			a.CreatedAt = now
		}
		if _, err := tx.ExecContext(ctx, saveArtifactSQL, a.ID, a.CredentialID, a.InstanceID,
			a.Type, a.Path, a.SHA256, a.Mode, a.CreatedAt.UTC().Format(time.RFC3339)); err != nil {
			return fmt.Errorf("store.issue_bundle: %w", err)
		}
	}
	if peer != nil {
		if _, err := tx.ExecContext(ctx, saveWGPeerSQL, peer.Platform, peer.Interface, peer.Name,
			peer.PublicKey, peer.AllowedIP, peer.Status, ts(peer.CreatedAt), ts(peer.RevokedAt)); err != nil {
			return fmt.Errorf("store.issue_bundle: %w", err)
		}
	}
	return tx.Commit()
}

// MarkRevoked 原子更新凭据状态与可选 peer 状态。
func (s *Store) MarkRevoked(ctx context.Context, credentialID string, at time.Time, peer *WGPeer) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store.revoke_bundle: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`UPDATE credentials SET status='revoked', updated_at=? WHERE id=?`,
		at.UTC().Format(time.RFC3339), credentialID); err != nil {
		return fmt.Errorf("store.revoke_bundle: %w", err)
	}
	if peer != nil {
		if _, err := tx.ExecContext(ctx,
			`UPDATE wg_peers SET status='revoked', revoked_at=? WHERE platform=? AND interface=? AND name=?`,
			ts(peer.RevokedAt), peer.Platform, peer.Interface, peer.Name); err != nil {
			return fmt.Errorf("store.revoke_bundle: %w", err)
		}
	}
	return tx.Commit()
}
