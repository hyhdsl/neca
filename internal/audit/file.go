// 本文件实现带轮转的 JSONL 审计文件。
package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hyhdsl/neca/internal/lockfile"
)

// FileLogger 串行写 JSONL 文件，并按大小轮转。
type FileLogger struct {
	mu            sync.Mutex
	path          string
	maxBytes      int64
	keep          int
	file          *os.File
	lockPath      string
	size          int64
	maxAgeDays    int
	maxTotalBytes int64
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
	return &FileLogger{path: path, lockPath: path + ".lock", maxBytes: maxBytes, keep: keep, file: f, size: info.Size()}, nil
}

func (l *FileLogger) acquiredLock() (*lockfile.Lock, error) {
	lock, err := lockfile.Acquire(l.lockPath)
	if err != nil {
		return nil, fmt.Errorf("audit.lock: %w", err)
	}
	return lock, nil
}

func (l *FileLogger) syncLocked() error {
	info, err := os.Stat(l.path)
	if err != nil {
		if os.IsNotExist(err) {
			return l.reopenLocked()
		}
		return fmt.Errorf("audit.stat: %w", err)
	}
	if l.file != nil {
		cur, err := l.file.Stat()
		if err == nil && os.SameFile(info, cur) {
			l.size = info.Size()
			return nil
		}
	}
	return l.reopenLocked()
}

func (l *FileLogger) reopenLocked() error {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("audit.open: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(l.path, 0o600)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("audit.stat: %w", err)
	}
	l.file = f
	l.size = info.Size()
	return nil
}

// SetRetention 设置保留策略并在当前文件上立即执行一次清理。
func (l *FileLogger) SetRetention(maxAgeDays int, maxTotalBytes int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.maxAgeDays = maxAgeDays
	l.maxTotalBytes = maxTotalBytes
	lock, err := l.acquiredLock()
	if err != nil {
		return
	}
	defer lock.Close()
	if l.file != nil {
		if err := l.syncLocked(); err != nil {
			return
		}
	}
	l.cleanupLocked()
}

// Cleanup 按保留策略清理轮转文件；当前活动文件永不删除。
func (l *FileLogger) Cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()
	lock, err := l.acquiredLock()
	if err != nil {
		return
	}
	defer lock.Close()
	if l.file != nil {
		if err := l.syncLocked(); err != nil {
			return
		}
	}
	l.cleanupLocked()
}

type rotationFile struct {
	path string
	info os.FileInfo
	num  int
}

func (l *FileLogger) cleanupLocked() {
	dir := filepath.Dir(l.path)
	base := filepath.Base(l.path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var files []rotationFile
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, base+".") {
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(name, base+"."))
		if err != nil || n <= 0 {
			continue
		}
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if l.keep == 0 || n > l.keep {
			_ = os.Remove(path)
			continue
		}
		files = append(files, rotationFile{path: path, info: info, num: n})
	}
	if l.maxAgeDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -l.maxAgeDays)
		kept := files[:0]
		for _, f := range files {
			if f.info.ModTime().Before(cutoff) {
				_ = os.Remove(f.path)
				continue
			}
			kept = append(kept, f)
		}
		files = kept
	}
	if l.maxTotalBytes <= 0 {
		return
	}
	total := l.size
	for _, f := range files {
		total += f.info.Size()
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].info.ModTime().Equal(files[j].info.ModTime()) {
			return files[i].num < files[j].num
		}
		return files[i].info.ModTime().Before(files[j].info.ModTime())
	})
	for _, f := range files {
		if total <= l.maxTotalBytes {
			break
		}
		total -= f.info.Size()
		_ = os.Remove(f.path)
	}
}

// Log 追加一条事件；超过上限时先轮转。
func (l *FileLogger) Log(event Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return fmt.Errorf("audit.closed")
	}
	lock, err := l.acquiredLock()
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := l.syncLocked(); err != nil {
		return err
	}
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
	l.cleanupLocked()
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
