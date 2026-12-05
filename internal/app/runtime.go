// 本文件实现运行态快照的读取与同步。
package app

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"time"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/i18n"
	opdriver "github.com/hyhdsl/neca/internal/platform/op"
	ssdriver "github.com/hyhdsl/neca/internal/platform/ss"
	"github.com/hyhdsl/neca/internal/runner"
	"github.com/hyhdsl/neca/internal/store"
)

func (a *App) instanceIDs(platformName string) []string {
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return nil
	}
	ids := make([]string, 0, len(cfg.Instances))
	for _, inst := range cfg.Instances {
		ids = append(ids, inst.ID)
	}
	return ids
}

// Clients 读取 OpenVPN 客户端快照。
func (a *App) Clients(ctx context.Context, platformName string) ([]store.OpenVPNClient, error) {
	return a.store.ListOpenVPNClients(ctx, a.instanceIDs(platformName))
}

// Connections 读取连接元数据。
func (a *App) Connections(ctx context.Context, platformName string) ([]store.Connection, error) {
	return a.store.ListConnections(ctx, a.instanceIDs(platformName))
}

// Pools 读取地址池元数据。
func (a *App) Pools(ctx context.Context, platformName string) ([]store.Pool, error) {
	return a.store.ListPools(ctx, a.instanceIDs(platformName))
}

// CRLs 读取 CRL 元数据。
func (a *App) CRLs(ctx context.Context) ([]store.CRL, error) {
	return a.store.ListCRLs(ctx)
}

func (a *App) actionRunner(cfg *config.Config) runner.Runner {
	r := runner.Runner{Prefix: cfg.Exec.Prefix}
	if cfg.Exec.Timeout != "" {
		if parsed, err := time.ParseDuration(cfg.Exec.Timeout); err == nil {
			r.Timeout = parsed
		}
	}
	return r
}

// SyncClients 通过 instance.status 动作刷新 OpenVPN 客户端快照。
func (a *App) SyncClients(ctx context.Context, platformName string) (int, error) {
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return 0, i18n.NewError("app.platform_not_configured", platformName)
	}
	if cfg.Platform != config.PlatformOP {
		return 0, fmt.Errorf("app: 平台 %s 不支持客户端快照", platformName)
	}
	r := a.actionRunner(cfg)
	total := 0
	now := time.Now().UTC()
	for _, inst := range cfg.Instances {
		if inst.Status == nil || len(inst.Status.Argv) == 0 {
			continue
		}
		cmd := runner.Command{Argv: inst.Status.Argv, Host: inst.Status.Host}
		if inst.Status.Timeout != "" {
			if parsed, err := time.ParseDuration(inst.Status.Timeout); err == nil {
				cmd.Timeout = parsed
			}
		}
		res, err := r.Run(ctx, cmd)
		if err != nil {
			return total, fmt.Errorf("app.clients: %s: %w", inst.ID, err)
		}
		parsed, err := opdriver.ParseStatus(res.Stdout)
		if err != nil {
			return total, err
		}
		clients := make([]store.OpenVPNClient, 0, len(parsed))
		for _, c := range parsed {
			clients = append(clients, store.OpenVPNClient{CN: c.CN, VirtualIP: c.VirtualIP, BytesRx: c.BytesRx, BytesTx: c.BytesTx, ConnectedSince: c.ConnectedSince})
		}
		if err := a.store.ReplaceOpenVPNClients(ctx, inst.ID, clients, now); err != nil {
			return total, err
		}
		total += len(clients)
	}
	if total == 0 {
		return 0, fmt.Errorf("app: 没有可用的 status 动作或客户端")
	}
	return total, nil
}

// SyncConnections 通过 exec.actions.connections 刷新连接元数据。
func (a *App) SyncConnections(ctx context.Context, platformName string) (int, error) {
	return a.syncSSState(ctx, platformName, "connections")
}

// SyncPools 通过 exec.actions.pools 刷新地址池元数据。
func (a *App) SyncPools(ctx context.Context, platformName string) (int, error) {
	return a.syncSSState(ctx, platformName, "pools")
}

func (a *App) syncSSState(ctx context.Context, platformName, actionName string) (int, error) {
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return 0, i18n.NewError("app.platform_not_configured", platformName)
	}
	if cfg.Platform != config.PlatformSS {
		return 0, fmt.Errorf("app: 平台 %s 不支持 %s 同步", platformName, actionName)
	}
	action, ok := cfg.Exec.Actions[actionName]
	if !ok || len(action.Argv) == 0 {
		return 0, fmt.Errorf("app: 未配置 exec.actions.%s", actionName)
	}
	cmd := runner.Command{Argv: action.Argv, Host: action.Host}
	if action.Timeout != "" {
		if parsed, err := time.ParseDuration(action.Timeout); err == nil {
			cmd.Timeout = parsed
		}
	}
	res, err := a.actionRunner(cfg).Run(ctx, cmd)
	if err != nil {
		return 0, fmt.Errorf("app.%s: %w", actionName, err)
	}
	if len(cfg.Instances) == 0 {
		return 0, fmt.Errorf("app: 缺少实例")
	}
	instance := cfg.Instances[0].ID
	now := time.Now().UTC()
	if actionName == "connections" {
		states := ssdriver.ParseConnections(res.Stdout)
		conns := make([]store.Connection, 0, len(states))
		for _, s := range states {
			conns = append(conns, store.Connection{Name: s.Name, LocalTS: s.LocalTS, RemoteTS: s.RemoteTS, PoolRef: s.PoolRef, Enabled: true})
		}
		return len(conns), a.store.ReplaceConnections(ctx, instance, conns, now)
	}
	states := ssdriver.ParsePools(res.Stdout)
	pools := make([]store.Pool, 0, len(states))
	for _, p := range states {
		pools = append(pools, store.Pool{Name: p.Name, CIDR: p.CIDR})
	}
	return len(pools), a.store.ReplacePools(ctx, instance, pools, now)
}

// syncCRL 读取并缓存 CRL 元数据；失败不影响吊销结果。
func (a *App) syncCRL(ctx context.Context, platformName string) error {
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return nil
	}
	path := cfg.Paths["crlFile"]
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "X509 CRL" {
		return fmt.Errorf("app.crl: 不是 PEM CRL")
	}
	crl, err := x509.ParseRevocationList(block.Bytes)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	return a.store.UpsertCRL(ctx, store.CRL{
		Issuer: crl.Issuer.String(), Path: path, SHA256: hex.EncodeToString(sum[:]),
		NextUpdate: crl.NextUpdate, GeneratedAt: time.Now().UTC(),
	})
}
