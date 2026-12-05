// 本文件实现 SQLite 一致性快照。
package store

import (
	"context"
	"fmt"
	"os"
)

// BackupTo 使用 VACUUM INTO 生成一致性数据库快照；path 必须不存在。
func (s *Store) BackupTo(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("store.backup: %s 已存在", path)
	}
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("store.backup: %w", err)
	}
	return nil
}
