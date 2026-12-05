// 本文件解析 swanctl --list-conns/--list-pools 文本。
package ss

import "strings"

// ConnectionState 是一条连接/child 元数据。
type ConnectionState struct {
	Name     string
	LocalTS  string
	RemoteTS string
	PoolRef  string
}

// PoolState 是一个地址池。
type PoolState struct {
	Name string
	CIDR string
}

// ParseConnections 解析 swanctl --list-conns 输出。
func ParseConnections(text string) []ConnectionState {
	var out []ConnectionState
	conn, child := "", ""
	localTS, remoteTS, pools := "", "", ""
	flush := func() {
		if localTS == "" && remoteTS == "" {
			return
		}
		name := conn
		if child != "" {
			name = conn + "/" + child
		}
		out = append(out, ConnectionState{Name: name, LocalTS: localTS, RemoteTS: remoteTS, PoolRef: pools})
		localTS, remoteTS = "", ""
	}
	for _, raw := range strings.Split(text, "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		trimmed := strings.TrimSpace(raw)
		if indent == 0 {
			flush()
			key, _ := splitKV(trimmed)
			conn = key
			child, pools = "", ""
			continue
		}
		if indent >= 4 && strings.HasSuffix(trimmed, ":") && !strings.Contains(trimmed, " ") {
			flush()
			child = strings.TrimSuffix(trimmed, ":")
			continue
		}
		key, value := splitKV(trimmed)
		switch key {
		case "local_ts":
			localTS = value
		case "remote_ts":
			remoteTS = value
		case "pools":
			pools = value
		}
	}
	flush()
	return out
}

// ParsePools 解析 swanctl --list-pools 输出。
func ParsePools(text string) []PoolState {
	var out []PoolState
	name, cidr := "", ""
	flush := func() {
		if name != "" {
			out = append(out, PoolState{Name: name, CIDR: cidr})
		}
		name, cidr = "", ""
	}
	for _, raw := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		key, value := splitKV(trimmed)
		if indent == 0 && key == "pool" {
			flush()
			name = value
			continue
		}
		if key == "base" {
			cidr = value
		}
	}
	flush()
	return out
}

func splitKV(line string) (string, string) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return line, ""
	}
	return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:])
}
