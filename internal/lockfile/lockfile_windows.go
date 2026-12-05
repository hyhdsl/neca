//go:build windows

// 本文件实现 Windows 下的独占文件锁。
package lockfile

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// Lock 是已持有的文件锁。
type Lock struct {
	f *os.File
}

// Acquire 以独占共享模式打开并锁定 path；调用方负责 Close。
func Acquire(path string) (*Lock, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("lockfile: %w", err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
		windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("lockfile: %w", err)
	}
	return &Lock{f: os.NewFile(uintptr(h), path)}, nil
}

// Close 释放锁并关闭文件。
func (l *Lock) Close() error {
	if l == nil || l.f == nil {
		return nil
	}
	return l.f.Close()
}
