// 本文件提供 Web 只读需要的审计与备份摘要；不返回文件路径或审计 detail。
package app

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
)

// AuditEntry 是脱敏后的审计事件视图。
type AuditEntry struct {
	Time       string `json:"time"`
	Event      string `json:"event"`
	Platform   string `json:"platform,omitempty"`
	Credential string `json:"credential,omitempty"`
	Outcome    string `json:"outcome,omitempty"`
	Actor      string `json:"actor,omitempty"`
}

// AuditEntries 读取最近 limit 条审计事件；文件不存在时返回空。
func (a *App) AuditEntries(limit int) ([]AuditEntry, error) {
	if a == nil || a.set == nil || a.set.Global == nil || a.set.Global.Audit.File == "" {
		return []AuditEntry{}, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	f, err := os.Open(a.set.Global.Audit.File)
	if err != nil {
		if os.IsNotExist(err) {
			return []AuditEntry{}, nil
		}
		return nil, err
	}
	defer f.Close()
	rows := make([]AuditEntry, 0, limit)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		var ev audit.Event
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			continue
		}
		actor := ev.Actor.UserID
		if actor == "" {
			actor = ev.Actor.ClientCN
		}
		rows = append(rows, AuditEntry{Time: ev.Timestamp, Event: ev.Event, Platform: ev.Platform, Credential: ev.Credential, Outcome: string(ev.Outcome), Actor: actor})
		if len(rows) > limit {
			rows = rows[len(rows)-limit:]
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

// BackupEntry 是脱敏后的备份摘要；不返回完整路径。
type BackupEntry struct {
	Name     string    `json:"name"`
	Bytes    int64     `json:"bytes"`
	Modified time.Time `json:"modified"`
}

// BackupEntries 读取备份目录中的 .tar.gz 摘要，按修改时间倒序。
func (a *App) BackupEntries(limit int) ([]BackupEntry, error) {
	if a == nil || a.set == nil || a.set.Global == nil || a.set.Global.Backup.Dir == "" {
		return []BackupEntry{}, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	entries, err := os.ReadDir(a.set.Global.Backup.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []BackupEntry{}, nil
		}
		return nil, err
	}
	rows := make([]BackupEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".tar.gz") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		rows = append(rows, BackupEntry{Name: filepath.Base(entry.Name()), Bytes: info.Size(), Modified: info.ModTime()})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Modified.After(rows[j].Modified) })
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}
