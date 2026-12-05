// 本文件实现审计 JSONL 的人类可读转换与 follow。
package logconvert

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hyhdsl/neca/internal/audit"
)

// Level 是展示级别。
type Level int

const (
	LevelInfo Level = iota
	LevelWarn
	LevelError
)

const (
	colorReset = "\x1b[0m"
	colorInfo  = "\x1b[32m"
	colorWarn  = "\x1b[33m"
	colorError = "\x1b[31m"
)

func (l Level) String() string {
	switch l {
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	default:
		return "INFO"
	}
}

// ParseLevel 解析最低展示级别。
func ParseLevel(raw string) (Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "info":
		return LevelInfo, nil
	case "warn", "warning":
		return LevelWarn, nil
	case "error", "err":
		return LevelError, nil
	default:
		return LevelInfo, fmt.Errorf("invalid level: %s", raw)
	}
}

// Options 是转换选项。
type Options struct {
	MinLevel  Level
	Since     time.Time
	Color     bool
	FromStart bool
}

// Stats 是一次转换的统计。
type Stats struct {
	Events    int
	Malformed int
	Filtered  int
}

// LevelFor 从审计 outcome 派生展示级别。
func LevelFor(event audit.Event) Level {
	switch event.Outcome {
	case audit.OutcomeSuccess:
		return LevelInfo
	case audit.OutcomeDenied:
		return LevelWarn
	case audit.OutcomeFailure:
		return LevelError
	default:
		return LevelWarn
	}
}

// Format 渲染单条审计事件。
func Format(event audit.Event, color bool) string {
	level := LevelFor(event)
	label := "[" + level.String() + "]"
	if color {
		switch level {
		case LevelInfo:
			label = colorInfo + label + colorReset
		case LevelWarn:
			label = colorWarn + label + colorReset
		case LevelError:
			label = colorError + label + colorReset
		}
	}
	ts := event.Timestamp
	if ts == "" {
		ts = "-"
	}
	ev := event.Event
	if ev == "" {
		ev = "-"
	}
	var b strings.Builder
	b.WriteString(ts)
	b.WriteByte(' ')
	b.WriteString(label)
	b.WriteByte(' ')
	b.WriteString(ev)
	field := func(name, value string) {
		if value != "" {
			b.WriteByte(' ')
			b.WriteString(name)
			b.WriteByte('=')
			b.WriteString(quote(value))
		}
	}
	field("platform", event.Platform)
	field("instance", event.Instance)
	field("credential", event.Credential)
	field("reason", event.Reason)
	field("actor", event.Actor.UserID)
	field("client_cn", event.Actor.ClientCN)
	field("origin", event.Source.Origin)
	field("ip", event.Source.IP)
	field("request_id", event.Source.RequestID)
	if event.Target != nil {
		field("target_type", event.Target.Type)
		field("target_id", event.Target.ID)
	}
	if len(event.Detail) > 0 {
		keys := make([]string, 0, len(event.Detail))
		for k := range event.Detail {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			field("detail."+k, event.Detail[k])
		}
	}
	return b.String()
}

func quote(value string) string {
	if value == "" {
		return "\"\""
	}
	need := false
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '"' || r == '=' {
			need = true
			break
		}
	}
	if !need {
		return value
	}
	return strconv.Quote(value)
}

// Render 一次性读取 JSONL；非法行跳过并写入 errw。
func Render(r io.Reader, w, errw io.Writer, opts Options) (Stats, error) {
	var stats Stats
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	line := 0
	for scanner.Scan() {
		line++
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" {
			continue
		}
		var event audit.Event
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			stats.Malformed++
			if errw != nil {
				fmt.Fprintf(errw, "logconverter: skip malformed line %d: %v\n", line, err)
			}
			continue
		}
		if !matches(event, opts) {
			stats.Filtered++
			continue
		}
		if _, err := fmt.Fprintln(w, Format(event, opts.Color)); err != nil {
			return stats, err
		}
		stats.Events++
	}
	if err := scanner.Err(); err != nil {
		return stats, err
	}
	return stats, nil
}

func matches(event audit.Event, opts Options) bool {
	if LevelFor(event) < opts.MinLevel {
		return false
	}
	if opts.Since.IsZero() {
		return true
	}
	ts, err := time.Parse(time.RFC3339Nano, event.Timestamp)
	if err != nil {
		return true
	}
	return !ts.Before(opts.Since)
}

// Follow 持续读取审计文件，处理截断与轮转；ctx 取消后返回 nil。
func Follow(ctx context.Context, path string, w, errw io.Writer, opts Options) error {
	var file *os.File
	var offset int64
	var current os.FileInfo
	open := func(fromStart bool) error {
		if file != nil {
			_ = file.Close()
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		info, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return err
		}
		file = f
		current = info
		offset = 0
		if !fromStart {
			offset = info.Size()
			_, err = f.Seek(offset, io.SeekStart)
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := open(opts.FromStart); err != nil {
		return err
	}
	defer func() {
		if file != nil {
			_ = file.Close()
		}
	}()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		if info, err := os.Stat(path); err == nil {
			if file == nil || current == nil || !os.SameFile(current, info) || info.Size() < offset {
				if err := open(true); err != nil {
					if errw != nil {
						fmt.Fprintf(errw, "logconverter: reopen: %v\n", err)
					}
				}
			}
		}
		if file != nil {
			if _, err := file.Seek(offset, io.SeekStart); err == nil {
				data, err := io.ReadAll(file)
				if err == nil {
					if idx := bytes.LastIndexByte(data, '\n'); idx >= 0 {
						chunk := data[:idx+1]
						offset += int64(len(chunk))
						if _, err := Render(bytes.NewReader(chunk), w, errw, opts); err != nil {
							return err
						}
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
