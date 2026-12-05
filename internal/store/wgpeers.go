// 本文件实现 WireGuard peer 元数据的持久化。
package store

import (
	"context"
	"fmt"
	"time"
)

// WGPeer 是一个 WireGuard peer 的元数据（不含私钥）。
type WGPeer struct {
	Platform  string
	Interface string
	Name      string
	PublicKey string
	AllowedIP string
	Status    string
	CreatedAt time.Time
	RevokedAt time.Time
}

// SaveWGPeer 插入或更新 peer。
func (s *Store) SaveWGPeer(ctx context.Context, p WGPeer) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO wg_peers(platform, interface, name, public_key, allowed_ip, status, created_at, revoked_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(platform, interface, name) DO UPDATE SET
			public_key = excluded.public_key,
			allowed_ip = excluded.allowed_ip,
			status = excluded.status,
			revoked_at = excluded.revoked_at`,
		p.Platform, p.Interface, p.Name, p.PublicKey, p.AllowedIP, p.Status, ts(p.CreatedAt), ts(p.RevokedAt))
	if err != nil {
		return fmt.Errorf("store.wg_peer: %w", err)
	}
	return nil
}

// RevokeWGPeer 标记 peer 为 revoked。
func (s *Store) RevokeWGPeer(ctx context.Context, platform, iface, name string, at time.Time) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE wg_peers SET status = 'revoked', revoked_at = ? WHERE platform = ? AND interface = ? AND name = ?`,
		ts(at), platform, iface, name)
	if err != nil {
		return fmt.Errorf("store.wg_peer_revoke: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("store.wg_peer_revoke: peer %s 不存在", name)
	}
	return nil
}
