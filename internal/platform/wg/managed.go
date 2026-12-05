// 本文件负责解析与写回 wg 配置文件中的 neca 管理块。
package wg

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	beginMarker = "# neca:begin"
	endMarker   = "# neca:end"
)

// managedPeer 是管理块中的一个 peer。
type managedPeer struct {
	Name      string
	PublicKey string
	AllowedIP string
	Created   string
}

// managedFile 是拆分后的配置文件：块外内容原样保留。
type managedFile struct {
	Head  string
	Tail  string
	Peers []managedPeer
}

func readManaged(path string) (*managedFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("wg.read: %w", err)
	}
	content := string(data)
	begin := strings.Index(content, beginMarker)
	end := strings.Index(content, endMarker)
	if begin < 0 && end < 0 {
		return &managedFile{Head: content}, nil
	}
	if begin < 0 || end < 0 || end < begin {
		return nil, fmt.Errorf("wg.read: 管理块标记不成对")
	}
	head := content[:begin]
	block := content[begin+len(beginMarker) : end]
	tail := content[end+len(endMarker):]
	peers, err := parseBlock(block)
	if err != nil {
		return nil, err
	}
	return &managedFile{Head: head, Tail: tail, Peers: peers}, nil
}

func parseBlock(block string) ([]managedPeer, error) {
	var peers []managedPeer
	var current *managedPeer
	flush := func() {
		if current != nil {
			peers = append(peers, *current)
			current = nil
		}
	}
	for _, line := range strings.Split(block, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "[Peer]":
			flush()
			current = &managedPeer{}
		case strings.HasPrefix(trimmed, "# neca:name "):
			if current == nil {
				return nil, fmt.Errorf("wg.read: name 出现在 [Peer] 之前")
			}
			current.Name = strings.TrimSpace(strings.TrimPrefix(trimmed, "# neca:name "))
		case strings.HasPrefix(trimmed, "# neca:created "):
			if current != nil {
				current.Created = strings.TrimSpace(strings.TrimPrefix(trimmed, "# neca:created "))
			}
		case strings.HasPrefix(trimmed, "PublicKey"):
			if current != nil {
				current.PublicKey = valueOf(trimmed)
			}
		case strings.HasPrefix(trimmed, "AllowedIPs"):
			if current != nil && current.AllowedIP == "" {
				current.AllowedIP = valueOf(trimmed)
			}
		}
	}
	flush()
	for _, p := range peers {
		if p.Name == "" || p.PublicKey == "" || p.AllowedIP == "" {
			return nil, fmt.Errorf("wg.read: peer 缺少 name/publicKey/allowedIP")
		}
	}
	return peers, nil
}

func valueOf(line string) string {
	if idx := strings.Index(line, "="); idx >= 0 {
		return strings.TrimSpace(line[idx+1:])
	}
	return ""
}

func renderManaged(m *managedFile) string {
	var b strings.Builder
	b.WriteString(m.Head)
	if m.Head != "" && !strings.HasSuffix(m.Head, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(beginMarker)
	b.WriteString("\n")
	for _, p := range m.Peers {
		b.WriteString("[Peer]\n")
		if p.Created != "" {
			b.WriteString("# neca:created " + p.Created + "\n")
		}
		b.WriteString("# neca:name " + p.Name + "\n")
		b.WriteString("PublicKey = " + p.PublicKey + "\n")
		b.WriteString("AllowedIPs = " + p.AllowedIP + "\n")
		b.WriteString("\n")
	}
	b.WriteString(endMarker)
	b.WriteString("\n")
	b.WriteString(m.Tail)
	return b.String()
}

func writeManaged(path string, m *managedFile) error {
	tmp := path + ".neca.tmp"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("wg.write: %w", err)
	}
	if err := os.WriteFile(tmp, []byte(renderManaged(m)), 0o600); err != nil {
		return fmt.Errorf("wg.write: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("wg.write: %w", err)
	}
	_ = os.Chmod(path, 0o600)
	return nil
}
