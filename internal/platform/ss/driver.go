// 本文件实现 strongSwan 的只读驱动骨架。
package ss

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/platform/indexfile"
	"github.com/hyhdsl/neca/internal/runner"
)

// Driver 是 strongSwan 的只读驱动。
type Driver struct {
	cfg *config.Config
	run platform.CommandRunner
}

// New 构造驱动并校验布局。
func New(cfg *config.Config) (*Driver, error) {
	if cfg == nil || cfg.Platform != config.PlatformSS {
		return nil, fmt.Errorf("ss: 平台配置缺失或类型错误")
	}
	switch cfg.Layout {
	case config.LayoutSwanctl, config.LayoutIPSecD, config.LayoutEasyRSA3:
	default:
		return nil, i18n.NewError("platform.layout_unsupported", cfg.Layout)
	}
	r := runner.Runner{Prefix: cfg.Exec.Prefix}
	if cfg.Exec.Timeout != "" {
		if parsed, err := time.ParseDuration(cfg.Exec.Timeout); err == nil {
			r.Timeout = parsed
		}
	}
	return &Driver{cfg: cfg, run: r}, nil
}

// NewWithRunner 使用注入的执行器构造驱动（测试用）。
func NewWithRunner(cfg *config.Config, run platform.CommandRunner) (*Driver, error) {
	d, err := New(cfg)
	if err != nil {
		return nil, err
	}
	d.run = run
	return d, nil
}

// Platform 返回平台名。
func (d *Driver) Platform() string { return string(config.PlatformSS) }

// Capabilities 返回只读能力。
func (d *Driver) Capabilities() platform.Capabilities {
	return platform.Capabilities{
		platform.CapList: true, platform.CapStatus: true,
		platform.CapIssue: true, platform.CapRevoke: true, platform.CapReload: true,
	}
}

// Validate 检查 index 路径。
func (d *Driver) Validate(context.Context) error {
	_, err := d.indexPath()
	return err
}

// List 从 index.txt 读取证书元数据。
func (d *Driver) List(context.Context) ([]credential.Credential, error) {
	path, err := d.indexPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ss.list: %w", err)
	}
	entries, err := indexfile.Parse(data)
	if err != nil {
		return nil, err
	}
	out := make([]credential.Credential, 0, len(entries))
	for _, e := range entries {
		out = append(out, credential.Credential{
			ID: credential.NewID(d.Platform(), d.instanceID(), e.CN), Platform: d.Platform(),
			InstanceID: d.instanceID(), Name: e.CN, Kind: credential.KindX509,
			Serial: e.Serial, Status: mapStatus(e.Status), NotAfter: e.NotAfter,
		})
	}
	return out, nil
}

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
		return "", fmt.Errorf("ss: paths.indexFile 未配置")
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
