//go:build !linux

// 本文件为非 Linux 构建提供 peer UID 占位，broker 只支持 Linux 生产环境。
package reload

import "net"

func peerUID(net.Conn) (uint32, bool) { return 0, false }
