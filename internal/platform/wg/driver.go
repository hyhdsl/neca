// 本文件实现 WireGuard 平台驱动（peer 签发、列表、吊销、状态与重载）。
package wg

import (
	"context"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/lockfile"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/runner"
)

var reName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Driver 是 WireGuard 驱动。
type Driver struct {
	cfg *config.Config
	run platform.CommandRunner
}

// New 构造驱动并校验配置引用的文件。
func New(cfg *config.Config) (*Driver, error) {
	r := runner.Runner{Prefix: cfg.Exec.Prefix}
	if cfg.Exec.Timeout != "" {
		if parsed, err := time.ParseDuration(cfg.Exec.Timeout); err == nil {
			r.Timeout = parsed
		}
	}
	d := &Driver{cfg: cfg, run: r}
	if err := d.Validate(context.Background()); err != nil {
		return nil, err
	}
	return d, nil
}

// NewWithRunner 使用注入的执行器构造驱动（测试用）。
func NewWithRunner(cfg *config.Config, run platform.CommandRunner) (*Driver, error) {
	d := &Driver{cfg: cfg, run: run}
	if err := d.Validate(context.Background()); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Driver) Platform() string { return "wg" }

func (d *Driver) Capabilities() platform.Capabilities {
	return platform.Capabilities{
		platform.CapList: true, platform.CapIssue: true, platform.CapRevoke: true,
		platform.CapReload: true, platform.CapStatus: true,
	}
}

// Validate 检查接口、管理块与必要文件。
func (d *Driver) Validate(context.Context) error {
	if d.interfaceName() == "" {
		return fmt.Errorf("wg.validate: 缺少接口实例")
	}
	if _, err := os.Stat(d.cfg.Paths["configFile"]); err != nil {
		return fmt.Errorf("wg.validate: %w", err)
	}
	if _, err := os.Stat(d.cfg.Paths["serverPublicKey"]); err != nil {
		return fmt.Errorf("wg.validate: %w", err)
	}
	if _, err := readManaged(d.cfg.Paths["configFile"]); err != nil {
		return err
	}
	if _, _, err := net.ParseCIDR(d.cfg.Pool); err != nil {
		return fmt.Errorf("wg.validate: %w", err)
	}
	return nil
}

func (d *Driver) interfaceName() string {
	if len(d.cfg.Instances) == 0 {
		return ""
	}
	return d.cfg.Instances[0].ID
}

// List 读取管理块中的 peer。
func (d *Driver) List(context.Context) ([]credential.Credential, error) {
	m, err := readManaged(d.cfg.Paths["configFile"])
	if err != nil {
		return nil, err
	}
	iface := d.interfaceName()
	out := make([]credential.Credential, 0, len(m.Peers))
	for _, p := range m.Peers {
		created, _ := time.Parse(time.RFC3339, p.Created)
		out = append(out, credential.Credential{
			ID: credential.NewID("wg", iface, p.Name), Platform: "wg", InstanceID: iface,
			Name: p.Name, Kind: credential.KindKeypair, Serial: fingerprint(p.PublicKey),
			Status: credential.StatusActive, CreatedAt: created,
		})
	}
	return out, nil
}

// Issue 生成 peer 密钥、分配 IP、写客户端配置并更新管理块。
func (d *Driver) Issue(_ context.Context, req platform.IssueRequest) (*platform.IssueResult, error) {
	name := strings.TrimSpace(req.Name)
	if !reName.MatchString(name) {
		return nil, fmt.Errorf("wg.issue: 名称不合法")
	}
	lock, err := lockfile.Acquire(d.cfg.Paths["configFile"] + ".neca.lock")
	if err != nil {
		return nil, fmt.Errorf("wg.issue lock: %w", err)
	}
	defer lock.Close()
	configPath := d.cfg.Paths["configFile"]
	m, err := readManaged(configPath)
	if err != nil {
		return nil, err
	}
	used := make(map[string]bool, len(m.Peers))
	for _, p := range m.Peers {
		if p.Name == name {
			return nil, fmt.Errorf("wg.issue: peer %s 已存在", name)
		}
		ip := strings.TrimSuffix(strings.Split(p.AllowedIP, ",")[0], "/32")
		used[ip] = true
	}
	priv, pub, err := generateKeypair()
	if err != nil {
		return nil, err
	}
	ip, err := allocateIP(d.cfg.Pool, used)
	if err != nil {
		return nil, err
	}
	serverPub, err := os.ReadFile(d.cfg.Paths["serverPublicKey"])
	if err != nil {
		return nil, fmt.Errorf("wg.issue: %w", err)
	}
	body := buildClientConf(priv, ip, d.cfg.DNS, strings.TrimSpace(string(serverPub)), d.cfg.Endpoint, d.cfg.AllowedIPs, d.cfg.Keepalive, 0)
	confPath, err := writeClientFile(d.cfg.Paths["clientsDir"], name, body)
	if err != nil {
		return nil, err
	}
	created := time.Now().UTC()
	m.Peers = append(m.Peers, managedPeer{Name: name, PublicKey: pub, AllowedIP: ip + "/32", Created: created.Format(time.RFC3339)})
	if err := writeManaged(configPath, m); err != nil {
		_ = os.Remove(confPath)
		return nil, err
	}
	return &platform.IssueResult{
		Credential: credential.Credential{
			ID: credential.NewID("wg", d.interfaceName(), name), Platform: "wg", InstanceID: d.interfaceName(),
			Name: name, Kind: credential.KindKeypair, Serial: fingerprint(pub), Status: credential.StatusActive,
			CreatedAt: created, UpdatedAt: created,
		},
		Files:    map[string]string{"conf": confPath},
		Metadata: map[string]string{"publicKey": pub, "allowedIp": ip},
	}, nil
}

// Revoke 从管理块移除 peer 并热加载。
func (d *Driver) Revoke(ctx context.Context, ref platform.CredentialRef, _ string) error {
	name := strings.TrimSpace(ref.Name)
	lock, err := lockfile.Acquire(d.cfg.Paths["configFile"] + ".neca.lock")
	if err != nil {
		return fmt.Errorf("wg.revoke lock: %w", err)
	}
	defer lock.Close()
	m, err := readManaged(d.cfg.Paths["configFile"])
	if err != nil {
		return err
	}
	kept := m.Peers[:0]
	found := false
	for _, p := range m.Peers {
		if p.Name == name {
			found = true
			continue
		}
		kept = append(kept, p)
	}
	if !found {
		return fmt.Errorf("wg.revoke: peer %s 不存在", name)
	}
	m.Peers = kept
	if err := writeManaged(d.cfg.Paths["configFile"], m); err != nil {
		return err
	}
	return d.Reload(ctx)
}

// Status 返回接口与配置状态。
func (d *Driver) Status(ctx context.Context) (*platform.Status, error) {
	st := &platform.Status{Platform: "wg", Layout: string(config.LayoutWGQuick), Healthy: true}
	st.Details = append(st.Details, "interface="+d.interfaceName(), "config="+d.cfg.Paths["configFile"], "pool="+d.cfg.Pool)
	m, err := readManaged(d.cfg.Paths["configFile"])
	if err != nil {
		st.Healthy = false
		st.Warnings = append(st.Warnings, err.Error())
		return st, nil
	}
	st.Details = append(st.Details, fmt.Sprintf("peers=%d", len(m.Peers)))
	res, err := d.run.Run(ctx, runner.Command{Argv: []string{"wg", "show", d.interfaceName()}})
	if err != nil {
		st.Healthy = false
		st.Warnings = append(st.Warnings, fmt.Sprintf("wg show: %v", err))
		return st, nil
	}
	peers := strings.Count(res.Stdout, "peer:")
	st.Details = append(st.Details, fmt.Sprintf("device_peers=%d", peers))
	return st, nil
}
