//go:build unix

// 本文件实现 Unix 下的独占文件锁。
package lockfile

import (
	"fmt"
	"os"
	"syscall"
)

// Lock 是已持有的文件锁。
type Lock struct {
	f *os.File
}

// Acquire 以独占方式锁定 path；调用方负责 Close。
func Acquire(path string) (*Lock, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lockfile: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lockfile: %w", err)
	}
	return &Lock{f: f}, nil
}

// Close 释放锁并关闭文件。
func (l *Lock) Close() error {
	if l == nil || l.f == nil {
		return nil
	}
	_ = syscall.Flock(int(l.f.Fd()), syscall.LOCK_UN)
	return l.f.Close()
}
