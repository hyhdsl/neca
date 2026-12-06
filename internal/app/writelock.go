// 本文件提供 CLI 与 necah 共享的写操作文件锁。
package app

import (
	"context"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/lockfile"
)

// AcquireWriteLock 获取与 CLI/necah 共享的写锁；锁文件紧邻 SQLite store。
func (a *App) AcquireWriteLock(ctx context.Context) (*lockfile.Lock, error) {
	storePath := ""
	if a != nil && a.set != nil && a.set.Global != nil {
		storePath = a.set.Global.StorePath
	}
	if storePath == "" {
		storePath = config.DefaultStorePath
	}
	return lockfile.AcquireContext(ctx, storePath+".write.lock")
}
