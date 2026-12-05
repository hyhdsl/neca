//go:build windows

// 本文件提供 Windows 下的空实现（CI/开发机不依赖文件锁）。
package lockfile

// Lock 是空锁。
type Lock struct{}

// Acquire 在 Windows 下不做锁定。
func Acquire(string) (*Lock, error) { return &Lock{}, nil }

// Close 释放空锁。
func (l *Lock) Close() error { return nil }
