// 本文件把 necat 的只读列表与危险操作接入 core，避免 TUI 复制证书业务逻辑。
package tui

import (
	"context"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/core"
	"github.com/hyhdsl/neca/internal/deps"
	necaI18n "github.com/hyhdsl/neca/internal/i18n"
)

// ExpiryView 是 TUI 只读到期概览；Days 是当前列表窗口。
type ExpiryView struct {
	Days    int
	Summary core.ExpirySummary
	Certs   []core.ExpiringCert
}

// Service 是 TUI 需要的最小业务接口，便于测试替换。
type Service interface {
	List(ctx context.Context) (*core.ListResult, error)
	Expiring(ctx context.Context, days int) (*ExpiryView, error)
	Issue(ctx context.Context, in IssueInput) (*core.CertificateResult, error)
	Revoke(ctx context.Context, cn string) (*core.CertificateResult, error)
	Trash(ctx context.Context, cn string) (*core.CertificateResult, error)
	SetLanguage(lang string) error
}

type coreService struct {
	d *deps.Deps
}

// NewService 加载现有配置并构造 TUI 业务适配器。
func NewService() (Service, error) {
	d, err := deps.New()
	if err != nil {
		return nil, err
	}
	return &coreService{d: d}, nil
}

func (s *coreService) List(ctx context.Context) (*core.ListResult, error) {
	return core.ListCerts(ctx, s.d.Config, s.d.Store, s.d.OpenSSL)
}

// Expiring 只读取 Web 证书列表并计算 30/60/90 天到期窗口，不修改证书。
func (s *coreService) Expiring(ctx context.Context, days int) (*ExpiryView, error) {
	if days != 30 && days != 60 && days != 90 {
		days = 30
	}
	list, err := core.ListWebCerts(ctx, s.d.Config, s.d.Store, s.d.OpenSSL)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	return &ExpiryView{
		Days:    days,
		Summary: core.BuildExpirySummary(list.Certs, now),
		Certs:   core.ExpiringWithin(list.Certs, now, days),
	}, nil
}

// SetLanguage 持久化控制台语言；写盘成功后才更新内存配置。
func (s *coreService) SetLanguage(lang string) error {
	normalized, err := necaI18n.NormalizeLanguage(lang)
	if err != nil {
		return err
	}
	cfg := *s.d.Config
	cfg.Language = normalized
	data, err := core.ConfigFileJSON(&cfg)
	if err != nil {
		return err
	}
	if err := core.WriteConfigFile(core.ConfigFilePath(), data); err != nil {
		return err
	}
	s.d.Config.Language = normalized
	return nil
}

func (s *coreService) Issue(ctx context.Context, in IssueInput) (*core.CertificateResult, error) {
	installersRaw := strings.TrimSpace(in.Installers)
	if installersRaw == "" {
		installersRaw = s.d.Config.Installers
	}
	installers, err := core.ParseInstallers(installersRaw)
	if err != nil {
		return nil, err
	}
	profile := s.d.Config.P12Profile
	if strings.TrimSpace(in.P12Profile) != "" {
		profile, err = core.ParseP12Profile(strings.TrimSpace(in.P12Profile))
		if err != nil {
			return nil, err
		}
	}
	result, err := core.IssueCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, core.IssueRequest{
		CN:         in.CN,
		Days:       in.Days,
		Platforms:  in.Platforms,
		Installers: installers,
		P12Profile: profile,
	})
	if err != nil {
		return nil, err
	}
	if warning := s.audit("issue", in.CN, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

func (s *coreService) Revoke(ctx context.Context, cn string) (*core.CertificateResult, error) {
	result, err := core.RevokeCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, s.d.Engine, cn, false)
	if err != nil {
		return nil, err
	}
	if warning := s.audit("revoke", cn, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

func (s *coreService) Trash(ctx context.Context, cn string) (*core.CertificateResult, error) {
	result, err := core.TrashCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, s.d.Engine, cn)
	if err != nil {
		return nil, err
	}
	if warning := s.audit("trash", cn, result); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

func (s *coreService) audit(action, cn string, result *core.CertificateResult) string {
	if result == nil {
		return ""
	}
	outcome := "ok"
	if result.Already {
		outcome = "already"
	}
	req := core.AuditRequest{
		Origin:    "tui",
		RequestID: core.NewAuditRequestID(),
		Actor:     "root",
		Target:    cn,
		Action:    action,
		CN:        cn,
		Serial:    result.Serial,
		Result:    outcome,
	}
	if err := core.AppendAuditEntry(s.d.Config, req); err != nil {
		return tuiText("service.audit_log_write_failed_the_business_operation_complete")
	}
	return ""
}
