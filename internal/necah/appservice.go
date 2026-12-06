// 本文件把 core app 的只读能力适配成 necah.Service。
package necah

import (
	"context"

	"github.com/hyhdsl/neca/internal/app"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/store"
)

// AppService 是 app.App 的只读适配器。
type AppService struct {
	App *app.App
}

func (s AppService) Platforms() []string { return s.App.Platforms() }
func (s AppService) List(ctx context.Context, platformName string) ([]credential.Credential, error) {
	return s.App.List(ctx, platformName)
}
func (s AppService) Show(ctx context.Context, platformName, name string) (*credential.Credential, error) {
	return s.App.Show(ctx, platformName, name)
}
func (s AppService) Status(ctx context.Context, platformName string) (*platform.Status, error) {
	return s.App.Status(ctx, platformName)
}
func (s AppService) Clients(ctx context.Context, platformName string) ([]store.OpenVPNClient, error) {
	return s.App.Clients(ctx, platformName)
}
func (s AppService) Connections(ctx context.Context, platformName string) ([]store.Connection, error) {
	return s.App.Connections(ctx, platformName)
}
func (s AppService) Pools(ctx context.Context, platformName string) ([]store.Pool, error) {
	return s.App.Pools(ctx, platformName)
}
func (s AppService) CRLs(ctx context.Context) ([]store.CRL, error) {
	return s.App.CRLs(ctx)
}
func (s AppService) Audit(ctx context.Context, limit int) ([]app.AuditEntry, error) {
	return s.App.AuditEntries(limit)
}
func (s AppService) Backups(ctx context.Context, limit int) ([]app.BackupEntry, error) {
	return s.App.BackupEntries(limit)
}
func (s AppService) CAStatus(ctx context.Context, platformName string) (*CAView, error) {
	info, err := s.App.CAStatus(ctx, platformName)
	if err != nil {
		return nil, err
	}
	return &CAView{
		Platform: info.Platform, Subject: info.Subject, Fingerprint: info.Fingerprint,
		NotBefore: info.NotBefore, NotAfter: info.NotAfter,
		CRLNextUpdate: info.CRLNextUpdate, CRLSHA256: info.CRLSHA256,
	}, nil
}
