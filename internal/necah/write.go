// 本文件提供 Phase 2B core 写服务的适配层；当前不接入协议或 Web，Enabled=false。
package necah

import (
	"context"
	"errors"

	"github.com/hyhdsl/neca/internal/app"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/platform"
)

// ErrWriteDisabled 表示写服务尚未启用。
var ErrWriteDisabled = errors.New("write disabled")

// ErrConfirmRequired 表示写操作缺少显式确认。
var ErrConfirmRequired = errors.New("write confirmation required")

// WriteIssueRequest 是 Issue 适配参数；不包含秘密。
type WriteIssueRequest struct {
	Platform string
	Name     string
	Profile  string
	Days     int
	Server   bool
	Confirm  bool
	DryRun   bool
}

// WriteRevokeRequest 是 Revoke 适配参数。
type WriteRevokeRequest struct {
	Platform string
	Name     string
	Reason   string
	Confirm  bool
	DryRun   bool
}

// WriteRenewRequest 是 Renew 适配参数。
type WriteRenewRequest struct {
	Platform string
	Name     string
	Profile  string
	Days     int
	Server   bool
	Confirm  bool
	DryRun   bool
}

// WriteService 是 core 写操作的适配接口；当前没有协议分派。
type WriteService interface {
	Issue(context.Context, WriteIssueRequest) (*platform.IssueResult, error)
	Revoke(context.Context, WriteRevokeRequest) error
	Renew(context.Context, WriteRenewRequest) (*platform.IssueResult, error)
}

// AppWriteService 包装 app.App；Enabled=false 时必须在接触 core 前拒绝。
type AppWriteService struct {
	App     *app.App
	Enabled bool
}

func (s AppWriteService) Issue(ctx context.Context, req WriteIssueRequest) (*platform.IssueResult, error) {
	if !s.Enabled {
		return nil, ErrWriteDisabled
	}
	if !req.Confirm {
		return nil, ErrConfirmRequired
	}
	if req.DryRun {
		return &platform.IssueResult{Credential: credential.Credential{Name: req.Name, Platform: req.Platform, Profile: req.Profile, Kind: credential.KindX509, Status: credential.StatusActive}}, nil
	}
	lock, err := s.App.AcquireWriteLock(ctx)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	return s.App.Issue(ctx, req.Platform, platform.IssueRequest{Name: req.Name, Profile: req.Profile, Days: req.Days, Server: req.Server})
}

func (s AppWriteService) Revoke(ctx context.Context, req WriteRevokeRequest) error {
	if !s.Enabled {
		return ErrWriteDisabled
	}
	if !req.Confirm {
		return ErrConfirmRequired
	}
	if req.DryRun {
		return nil
	}
	lock, err := s.App.AcquireWriteLock(ctx)
	if err != nil {
		return err
	}
	defer lock.Close()
	return s.App.Revoke(ctx, req.Platform, platform.CredentialRef{Name: req.Name}, req.Reason)
}

func (s AppWriteService) Renew(ctx context.Context, req WriteRenewRequest) (*platform.IssueResult, error) {
	if !s.Enabled {
		return nil, ErrWriteDisabled
	}
	if !req.Confirm {
		return nil, ErrConfirmRequired
	}
	if req.DryRun {
		return &platform.IssueResult{Credential: credential.Credential{Name: req.Name, Platform: req.Platform, Profile: req.Profile, Kind: credential.KindX509, Status: credential.StatusActive}}, nil
	}
	lock, err := s.App.AcquireWriteLock(ctx)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	return s.App.Renew(ctx, req.Platform, req.Name, platform.IssueRequest{Profile: req.Profile, Days: req.Days, Server: req.Server})
}
