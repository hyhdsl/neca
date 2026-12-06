// 本文件实现顶层 CA 创建与校验的用例。
package app

import (
	"context"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/ca"
)

// CreateCA 离线创建 CA；不写数据库、不自动 adopt。
func (a *App) CreateCA(ctx context.Context, req ca.CreateRequest) (*ca.CreateResult, error) {
	_ = ctx
	res, err := ca.Create(req)
	if err != nil {
		a.logContext(ctx, "ca.create", audit.OutcomeFailure, "", "", map[string]string{"error": err.Error()})
		return nil, err
	}
	if !res.DryRun {
		a.logContext(ctx, "ca.create", audit.OutcomeSuccess, "", "", map[string]string{
			"subject": res.Subject, "fingerprint": res.Fingerprint,
			"notAfter": res.NotAfter.UTC().Format(time.RFC3339),
		})
	}
	return res, nil
}

// VerifyCA 校验 CA 目录。
func (a *App) VerifyCA(ctx context.Context, dir string) (*ca.CA, error) {
	_ = ctx
	return ca.Verify(dir)
}
