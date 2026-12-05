// 本文件解析 OpenSSL index.txt（easy-rsa / openssl ca 共用）。
package indexfile

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Status 是索引中的证书状态。
type Status string

const (
	StatusActive  Status = "active"
	StatusRevoked Status = "revoked"
	StatusExpired Status = "expired"
)

// Entry 是 index.txt 的一行。
type Entry struct {
	CN            string
	Serial        string
	Subject       string
	Status        Status
	NotAfter      time.Time
	RevokedAt     time.Time
	RevokedReason string
}

var reCN = regexp.MustCompile("(?:^|/)CN=([^/]+)")

// Parse 解析 index.txt；空行跳过，格式错误返回带行号的错误。
func Parse(data []byte) ([]Entry, error) {
	var out []Entry
	lines := bytes.Split(data, []byte("\n"))
	for i, raw := range lines {
		line := strings.TrimRight(string(raw), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 6 {
			return nil, fmt.Errorf("indexfile.parse: 第 %d 行字段不足", i+1)
		}
		entry := Entry{Serial: fields[3], Subject: fields[5]}
		switch fields[0] {
		case "V":
			entry.Status = StatusActive
		case "R":
			entry.Status = StatusRevoked
		case "E":
			entry.Status = StatusExpired
		default:
			return nil, fmt.Errorf("indexfile.parse: 第 %d 行未知状态 %q", i+1, fields[0])
		}
		expiry, err := parseTime(fields[1])
		if err != nil {
			return nil, fmt.Errorf("indexfile.parse: 第 %d 行到期时间: %w", i+1, err)
		}
		entry.NotAfter = expiry
		if fields[2] != "" {
			revokedRaw := fields[2]
			if idx := strings.Index(revokedRaw, ","); idx >= 0 {
				entry.RevokedReason = revokedRaw[idx+1:]
				revokedRaw = revokedRaw[:idx]
			}
			revoked, err := parseTime(revokedRaw)
			if err != nil {
				return nil, fmt.Errorf("indexfile.parse: 第 %d 行吊销时间: %w", i+1, err)
			}
			entry.RevokedAt = revoked
		}
		if m := reCN.FindStringSubmatch(fields[5]); len(m) == 2 {
			entry.CN = m[1]
		} else {
			entry.CN = fields[5]
		}
		out = append(out, entry)
	}
	return out, nil
}

func parseTime(s string) (time.Time, error) {
	s = strings.TrimSuffix(strings.TrimSpace(s), "Z")
	return time.ParseInLocation("060102150405", s, time.UTC)
}
