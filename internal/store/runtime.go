// 本文件实现平台运行态快照与配置缓存的存取。
package store

import (
	"context"
	"fmt"
	"time"
)

// OpenVPNClient 是最近一次采样的客户端快照；不保存真实远端 IP。
type OpenVPNClient struct {
	InstanceID     string
	CN             string
	VirtualIP      string
	BytesRx        int64
	BytesTx        int64
	ConnectedSince time.Time
}

// Connection 是 swanctl/ipsec 连接元数据。
type Connection struct {
	InstanceID string
	Name       string
	Kind       string
	LocalTS    string
	RemoteTS   string
	CertRef    string
	PoolRef    string
	Enabled    bool
}

// Pool 是虚拟 IP 池。
type Pool struct {
	InstanceID string
	Name       string
	CIDR       string
}

// CRL 是 CRL 元数据。
type CRL struct {
	Issuer      string
	Path        string
	SHA256      string
	NextUpdate  time.Time
	GeneratedAt time.Time
}

// ConfigSnapshot 是配置文件哈希快照。
type ConfigSnapshot struct {
	InstanceID string
	File       string
	SHA256     string
	ParsedAt   time.Time
}

// ReplaceOpenVPNClients 用最近一次采样覆盖实例的客户端快照。
func (s *Store) ReplaceOpenVPNClients(ctx context.Context, instanceID string, clients []OpenVPNClient, sampledAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store.clients_tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM openvpn_clients WHERE instance_id=?`, instanceID); err != nil {
		return fmt.Errorf("store.clients_delete: %w", err)
	}
	const insert = `INSERT INTO openvpn_clients(instance_id, cn, virtual_ip, bytes_rx, bytes_tx, connected_since, sampled_at) VALUES(?,?,?,?,?,?,?)`
	for _, c := range clients {
		if _, err := tx.ExecContext(ctx, insert, instanceID, c.CN, c.VirtualIP, c.BytesRx, c.BytesTx, ts(c.ConnectedSince), ts(sampledAt)); err != nil {
			return fmt.Errorf("store.clients_insert: %w", err)
		}
	}
	return tx.Commit()
}

// ReplaceConnections 用解析结果覆盖实例的连接元数据。
func (s *Store) ReplaceConnections(ctx context.Context, instanceID string, conns []Connection, updatedAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store.conn_tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE instance_id=?`, instanceID); err != nil {
		return fmt.Errorf("store.conn_delete: %w", err)
	}
	const insert = `INSERT INTO connections(instance_id, name, kind, local_ts, remote_ts, cert_ref, pool_ref, enabled, updated_at) VALUES(?,?,?,?,?,?,?,?,?)`
	for _, c := range conns {
		if _, err := tx.ExecContext(ctx, insert, instanceID, c.Name, c.Kind, c.LocalTS, c.RemoteTS, c.CertRef, c.PoolRef, c.Enabled, ts(updatedAt)); err != nil {
			return fmt.Errorf("store.conn_insert: %w", err)
		}
	}
	return tx.Commit()
}

// ReplacePools 用解析结果覆盖实例的池元数据。
func (s *Store) ReplacePools(ctx context.Context, instanceID string, pools []Pool, updatedAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store.pool_tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM pools WHERE instance_id=?`, instanceID); err != nil {
		return fmt.Errorf("store.pool_delete: %w", err)
	}
	const insert = `INSERT INTO pools(instance_id, name, cidr, updated_at) VALUES(?,?,?,?)`
	for _, p := range pools {
		if _, err := tx.ExecContext(ctx, insert, instanceID, p.Name, p.CIDR, ts(updatedAt)); err != nil {
			return fmt.Errorf("store.pool_insert: %w", err)
		}
	}
	return tx.Commit()
}

// UpsertCRL 写入/更新 CRL 元数据。
func (s *Store) UpsertCRL(ctx context.Context, crl CRL) error {
	const stmt = `
INSERT INTO crls(issuer, path, sha256, next_update, generated_at) VALUES(?,?,?,?,?)
ON CONFLICT(issuer) DO UPDATE SET
	path=excluded.path, sha256=excluded.sha256,
	next_update=excluded.next_update, generated_at=excluded.generated_at`
	if _, err := s.db.ExecContext(ctx, stmt, crl.Issuer, crl.Path, crl.SHA256, ts(crl.NextUpdate), ts(crl.GeneratedAt)); err != nil {
		return fmt.Errorf("store.upsert_crl: %w", err)
	}
	return nil
}

// SaveConfigSnapshot 写入/更新配置哈希。
func (s *Store) SaveConfigSnapshot(ctx context.Context, snap ConfigSnapshot) error {
	const stmt = `
INSERT INTO config_snapshots(instance_id, file, sha256, parsed_at) VALUES(?,?,?,?)
ON CONFLICT(instance_id, file) DO UPDATE SET
	sha256=excluded.sha256, parsed_at=excluded.parsed_at`
	if _, err := s.db.ExecContext(ctx, stmt, snap.InstanceID, snap.File, snap.SHA256, ts(snap.ParsedAt)); err != nil {
		return fmt.Errorf("store.save_snapshot: %w", err)
	}
	return nil
}

// AppendReloadEvent 追加一条重载事件。
func (s *Store) AppendReloadEvent(ctx context.Context, instanceID string, at time.Time, ok bool, detail string) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO reload_events(instance_id, at, ok, detail) VALUES(?,?,?,?)`,
		instanceID, ts(at), ok, detail); err != nil {
		return fmt.Errorf("store.reload_event: %w", err)
	}
	return nil
}
