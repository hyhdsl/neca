// 本文件验证 CLI 与 necah 共享的 store 写锁。
package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/config"
)

func TestSharedWriteLockAcrossApps(t *testing.T) {
	dir := t.TempDir()
	set := &config.Set{Dir: dir, Global: &config.Global{SchemaVersion: 1, StorePath: filepath.Join(dir, "neca.db")}}
	a := &App{set: set}
	b := &App{set: set}
	first, err := a.AcquireWriteLock(context.Background())
	if err != nil {
		t.Fatalf("first lock: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := b.AcquireWriteLock(ctx); err == nil {
		t.Fatal("second app acquired the same write lock while held")
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first lock: %v", err)
	}
	second, err := b.AcquireWriteLock(context.Background())
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	_ = second.Close()
}
