// 本文件解析 OpenVPN status 输出（v3 CSV 与经典格式）。
package op

import (
	"encoding/csv"
	"strconv"
	"strings"
	"time"
)

// ClientStatus 是一条客户端采样；不包含真实远端 IP。
type ClientStatus struct {
	CN             string
	VirtualIP      string
	BytesRx        int64
	BytesTx        int64
	ConnectedSince time.Time
}

// ParseStatus 解析 OpenVPN status 文本。
func ParseStatus(text string) ([]ClientStatus, error) {
	lines := strings.Split(text, "\n")
	var header []string
	var out []ClientStatus
	for _, line := range lines {
		if !strings.Contains(line, ",") {
			continue
		}
		rec, err := csv.NewReader(strings.NewReader(line)).Read()
		if err != nil || len(rec) < 2 {
			continue
		}
		if rec[0] == "HEADER" && len(rec) > 2 && rec[1] == "CLIENT_LIST" {
			header = rec[2:]
			continue
		}
		if rec[0] == "CLIENT_LIST" && len(header) > 0 {
			get := func(name string) string {
				for i, h := range header {
					if h == name && i+1 < len(rec) {
						return rec[i+1]
					}
				}
				return ""
			}
			out = append(out, ClientStatus{
				CN:             get("Common Name"),
				VirtualIP:      get("Virtual Address"),
				BytesRx:        parseInt(get("Bytes Received")),
				BytesTx:        parseInt(get("Bytes Sent")),
				ConnectedSince: parseTime(get("Connected Since")),
			})
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	return parseClassic(lines), nil
}

func parseClassic(lines []string) []ClientStatus {
	var out []ClientStatus
	var header []string
	inClients := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Common Name,Real Address") {
			rec, err := csv.NewReader(strings.NewReader(trimmed)).Read()
			if err == nil {
				header = rec
				inClients = true
			}
			continue
		}
		if !inClients {
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "ROUTING TABLE") || strings.HasPrefix(trimmed, "GLOBAL STATS") {
			inClients = false
			continue
		}
		rec, err := csv.NewReader(strings.NewReader(trimmed)).Read()
		if err != nil || len(rec) < len(header) {
			continue
		}
		get := func(name string) string {
			for i, h := range header {
				if h == name && i < len(rec) {
					return rec[i]
				}
			}
			return ""
		}
		out = append(out, ClientStatus{
			CN:             get("Common Name"),
			VirtualIP:      get("Virtual Address"),
			BytesRx:        parseInt(get("Bytes Received")),
			BytesTx:        parseInt(get("Bytes Sent")),
			ConnectedSince: parseTime(get("Connected Since")),
		})
	}
	return out
}

func parseInt(v string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return n
}

func parseTime(v string) time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339} {
		if t, err := time.Parse(layout, strings.TrimSpace(v)); err == nil {
			return t
		}
	}
	return time.Time{}
}
