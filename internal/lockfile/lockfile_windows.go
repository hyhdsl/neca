//go:build windows

// 本文件实现 Windows 下的独占文件锁。
package lockfile

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// Lock 是已持有的文件锁。
type Lock struct {
	f *os.File
}

// Acquire 以独占方式打开并锁定 path；调用方负责 Close。
func Acquire(path string) (*Lock, error) {
	return AcquireContext(context.Background(), path)
}

// AcquireContext 以独占方式锁定 path，并在等待时响应 ctx 取消。
func AcquireContext(ctx context.Context, path string) (*Lock, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("lockfile: %w", err)
	}
	for {
		h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
			windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			return &Lock{f: os.NewFile(uintptr(h), path)}, nil
		}
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, fmt.Errorf("lockfile: %w", err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Close 释放锁并关闭文件。
func (l *Lock) Close() error {
	if l == nil || l.f == nil {
		return nil
	}
	return l.f.Close()
}
