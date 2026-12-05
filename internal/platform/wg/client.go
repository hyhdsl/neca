// 本文件实现 WireGuard 密钥生成、IP 分配与客户端配置。
package wg

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/curve25519"
)

const nl = "\n"

func generateKeypair() (string, string, error) {
	var priv [32]byte
	if _, err := rand.Read(priv[:]); err != nil {
		return "", "", fmt.Errorf("wg.key: %w", err)
	}
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64
	pub, err := curve25519.X25519(priv[:], curve25519.Basepoint)
	if err != nil {
		return "", "", fmt.Errorf("wg.key: %w", err)
	}
	return base64.StdEncoding.EncodeToString(priv[:]), base64.StdEncoding.EncodeToString(pub), nil
}

func fingerprint(publicKey string) string {
	sum := sha256.Sum256([]byte(publicKey))
	return strings.ToUpper(hex.EncodeToString(sum[:8]))
}

func allocateIP(pool string, used map[string]bool) (string, error) {
	ip, ipnet, err := net.ParseCIDR(pool)
	if err != nil {
		return "", fmt.Errorf("wg.pool: %w", err)
	}
	base := ip.To4()
	if base == nil {
		return "", fmt.Errorf("wg.pool: 仅支持 IPv4")
	}
	ones, bits := ipnet.Mask.Size()
	if bits != 32 || ones < 8 {
		return "", fmt.Errorf("wg.pool: 前缀过小")
	}
	network := base.Mask(ipnet.Mask)
	next := append(net.IP(nil), network...)
	increment(next)
	if ones <= 30 {
		increment(next)
	}
	broadcast := make(net.IP, len(network))
	for i := range network {
		broadcast[i] = network[i] | ^ipnet.Mask[i]
	}
	for i := 0; i < 1<<16; i++ {
		if next.Equal(broadcast) {
			break
		}
		text := next.String()
		if !used[text] {
			return text, nil
		}
		increment(next)
	}
	return "", fmt.Errorf("wg.pool: 无可用地址")
}

func increment(ip net.IP) {
	for i := len(ip) - 1; i >= 0; i-- {
		ip[i]++
		if ip[i] != 0 {
			return
		}
	}
}

func buildClientConf(priv, address, dns, serverPub, endpoint, allowed string, keepalive, mtu int) string {
	if allowed == "" {
		allowed = "0.0.0.0/0, ::/0"
	}
	if keepalive <= 0 {
		keepalive = 25
	}
	var b strings.Builder
	lines := []string{
		"[Interface]",
		"PrivateKey = " + priv,
		"Address = " + address + "/32",
	}
	if dns != "" {
		lines = append(lines, "DNS = "+dns)
	}
	if mtu > 0 {
		lines = append(lines, fmt.Sprintf("MTU = %d", mtu))
	}
	lines = append(lines, "", "[Peer]", "PublicKey = "+serverPub, "Endpoint = "+endpoint, "AllowedIPs = "+allowed, fmt.Sprintf("PersistentKeepalive = %d", keepalive))
	for _, line := range lines {
		b.WriteString(line)
		b.WriteString(nl)
	}
	return b.String()
}

func writeClientFile(dir, name, body string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("wg.client: %w", err)
	}
	path := filepath.Join(dir, name+".conf")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return "", fmt.Errorf("wg.client: %w", err)
	}
	_ = os.Chmod(path, 0o600)
	return path, nil
}
