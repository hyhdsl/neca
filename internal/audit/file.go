// 本文件实现带轮转的 JSONL 审计文件。
package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// FileLogger 串行写 JSONL 文件，并按大小轮转。
type FileLogger struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	keep     int
	file     *os.File
	size     int64
}

// OpenFile 打开/创建审计文件；目录 0700、文件 0600。
func OpenFile(path string, maxBytes int64, keep int) (*FileLogger, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("audit.mkdir: %w", err)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("audit.open: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(path, 0o600)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("audit.stat: %w", err)
	}
	return &FileLogger{path: path, maxBytes: maxBytes, keep: keep, file: f, size: info.Size()}, nil
}

// Log 追加一条事件；超过上限时先轮转。
func (l *FileLogger) Log(event Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	data, err := prepare(&event)
	if err != nil {
		return err
	}
	if l.maxBytes > 0 && l.size+int64(len(data)) > l.maxBytes {
		if err := l.rotateLocked(); err != nil {
			return err
		}
	}
	n, err := l.file.Write(data)
	l.size += int64(n)
	if err != nil {
		return fmt.Errorf("audit.write: %w", err)
	}
	return nil
}

// Close 关闭当前文件。
func (l *FileLogger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func (l *FileLogger) rotateLocked() error {
	if l.file != nil {
		if err := l.file.Close(); err != nil {
			return fmt.Errorf("audit.rotate_close: %w", err)
		}
	}
	if l.keep > 0 {
		oldest := fmt.Sprintf("%s.%d", l.path, l.keep)
		_ = os.Remove(oldest)
		for i := l.keep - 1; i >= 1; i-- {
			_ = os.Rename(fmt.Sprintf("%s.%d", l.path, i), fmt.Sprintf("%s.%d", l.path, i+1))
		}
		_ = os.Rename(l.path, l.path+".1")
	} else {
		_ = os.Remove(l.path)
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("audit.rotate_open: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(l.path, 0o600)
	}
	l.file = f
	l.size = 0
	return nil
}

// prepare 补齐 schema/时间戳并编码为一行 JSON。
func prepare(event *Event) ([]byte, error) {
	if event.Schema == 0 {
		event.Schema = SchemaVersion
	}
	if event.Timestamp == "" {
		event.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if event.Service == "" || event.Event == "" {
		return nil, fmt.Errorf("audit.missing_fields: service/event")
	}
	data, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("audit.encode: %w", err)
	}
	return append(data, '\n'), nil
}
