// 本文件读取运行态快照。
package store

import (
	"context"
	"database/sql"
	"fmt"
)

func wanted(id string, ids []string) bool {
	if len(ids) == 0 {
		return true
	}
	for _, want := range ids {
		if want == id {
			return true
		}
	}
	return false
}

// ListOpenVPNClients 读取客户端快照；instanceIDs 为空时返回全部。
func (s *Store) ListOpenVPNClients(ctx context.Context, instanceIDs []string) ([]OpenVPNClient, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT instance_id, cn, virtual_ip, bytes_rx, bytes_tx, connected_since FROM openvpn_clients ORDER BY instance_id, cn`)
	if err != nil {
		return nil, fmt.Errorf("store.list_clients: %w", err)
	}
	defer rows.Close()
	var out []OpenVPNClient
	for rows.Next() {
		var c OpenVPNClient
		var vip, since sql.NullString
		var rx, tx sql.NullInt64
		if err := rows.Scan(&c.InstanceID, &c.CN, &vip, &rx, &tx, &since); err != nil {
			return nil, err
		}
		if !wanted(c.InstanceID, instanceIDs) {
			continue
		}
		c.VirtualIP = vip.String
		c.BytesRx = rx.Int64
		c.BytesTx = tx.Int64
		c.ConnectedSince = parseTS(since)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListConnections 读取连接元数据。
func (s *Store) ListConnections(ctx context.Context, instanceIDs []string) ([]Connection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT instance_id, name, kind, local_ts, remote_ts, cert_ref, pool_ref, enabled FROM connections ORDER BY instance_id, name`)
	if err != nil {
		return nil, fmt.Errorf("store.list_connections: %w", err)
	}
	defer rows.Close()
	var out []Connection
	for rows.Next() {
		var c Connection
		var kind, local, remote, cert, pool sql.NullString
		var enabled sql.NullBool
		if err := rows.Scan(&c.InstanceID, &c.Name, &kind, &local, &remote, &cert, &pool, &enabled); err != nil {
			return nil, err
		}
		if !wanted(c.InstanceID, instanceIDs) {
			continue
		}
		c.Kind, c.LocalTS, c.RemoteTS, c.CertRef, c.PoolRef = kind.String, local.String, remote.String, cert.String, pool.String
		c.Enabled = enabled.Bool
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListPools 读取地址池元数据。
func (s *Store) ListPools(ctx context.Context, instanceIDs []string) ([]Pool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT instance_id, name, cidr FROM pools ORDER BY instance_id, name`)
	if err != nil {
		return nil, fmt.Errorf("store.list_pools: %w", err)
	}
	defer rows.Close()
	var out []Pool
	for rows.Next() {
		var p Pool
		var cidr sql.NullString
		if err := rows.Scan(&p.InstanceID, &p.Name, &cidr); err != nil {
			return nil, err
		}
		if !wanted(p.InstanceID, instanceIDs) {
			continue
		}
		p.CIDR = cidr.String
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListCRLs 读取 CRL 元数据。
func (s *Store) ListCRLs(ctx context.Context) ([]CRL, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT issuer, path, sha256, next_update, generated_at FROM crls ORDER BY issuer`)
	if err != nil {
		return nil, fmt.Errorf("store.list_crls: %w", err)
	}
	defer rows.Close()
	var out []CRL
	for rows.Next() {
		var c CRL
		var path, sum, next, gen sql.NullString
		if err := rows.Scan(&c.Issuer, &path, &sum, &next, &gen); err != nil {
			return nil, err
		}
		c.Path, c.SHA256 = path.String, sum.String
		c.NextUpdate = parseTS(next)
		c.GeneratedAt = parseTS(gen)
		out = append(out, c)
	}
	return out, rows.Err()
}
