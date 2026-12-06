//go:build !linux

// 本文件为非 Linux 构建提供明确的 peer credentials 不可用错误。
package necah

import (
	"errors"
	"net"
)

func peerCredentials(net.Conn) (int, int, error) {
	return 0, 0, errors.New("peer credentials are supported on Linux only")
}
