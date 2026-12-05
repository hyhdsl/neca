// 本文件实现 OpenVPN 的只读驱动骨架。
package op

import (
	"context"
	"fmt"
	"os"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/platform/indexfile"
)

// Driver 是 OpenVPN 的只读驱动。
type Driver struct {
	cfg *config.Config
}

// New 构造驱动并校验布局。
func New(cfg *config.Config) (*Driver, error) {
	if cfg == nil || cfg.Platform != config.PlatformOP {
		return nil, fmt.Errorf("op: 平台配置缺失或类型错误")
	}
	switch cfg.Layout {
	case config.LayoutEasyRSA3, config.LayoutOpenSSLCA:
	default:
		return nil, fmt.Errorf("op: 不支持的 layout %q", cfg.Layout)
	}
	return &Driver{cfg: cfg}, nil
}

// Platform 返回平台名。
func (d *Driver) Platform() string { return string(config.PlatformOP) }

// Capabilities 返回只读能力。
func (d *Driver) Capabilities() platform.Capabilities {
	return platform.Capabilities{platform.CapList: true, platform.CapStatus: true}
}

// Validate 检查 index 路径。
func (d *Driver) Validate(context.Context) error {
	_, err := d.indexPath()
	return err
}

// List 从 easy-rsa/openssl index 读取证书元数据。
func (d *Driver) List(context.Context) ([]credential.Credential, error) {
	path, err := d.indexPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("op.list: %w", err)
	}
	entries, err := indexfile.Parse(data)
	if err != nil {
		return nil, err
	}
	out := make([]credential.Credential, 0, len(entries))
	for _, e := range entries {
		out = append(out, credential.Credential{
			ID: credential.NewID(d.Platform(), "pki", e.CN), Platform: d.Platform(),
			InstanceID: "pki", Name: e.CN, Kind: credential.KindX509,
			Serial: e.Serial, Status: mapStatus(e.Status), NotAfter: e.NotAfter,
		})
	}
	return out, nil
}

// Issue 尚未实现。
func (d *Driver) Issue(context.Context, platform.IssueRequest) (*platform.IssueResult, error) {
	return nil, platform.ErrUnsupported
}

// Revoke 尚未实现。
func (d *Driver) Revoke(context.Context, platform.CredentialRef, string) error {
	return platform.ErrUnsupported
}

// Reload 尚未实现。
func (d *Driver) Reload(context.Context) error { return platform.ErrUnsupported }

// Status 检查 index 是否可读。
func (d *Driver) Status(context.Context) (*platform.Status, error) {
	path, err := d.indexPath()
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return &platform.Status{Platform: d.Platform(), Layout: string(d.cfg.Layout), Healthy: false, Details: []string{err.Error()}}, nil
	}
	return &platform.Status{Platform: d.Platform(), Layout: string(d.cfg.Layout), Healthy: true, Details: []string{path, info.ModTime().UTC().Format("2006-01-02T15:04:05Z")}}, nil
}

func (d *Driver) indexPath() (string, error) {
	path := d.cfg.Paths["indexFile"]
	if path == "" {
		return "", fmt.Errorf("op: paths.indexFile 未配置")
	}
	return path, nil
}

func mapStatus(s indexfile.Status) credential.Status {
	switch s {
	case indexfile.StatusRevoked:
		return credential.StatusRevoked
	case indexfile.StatusExpired:
		return credential.StatusExpired
	default:
		return credential.StatusActive
	}
}
