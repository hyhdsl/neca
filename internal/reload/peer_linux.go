//go:build linux

// 本文件在 Linux 上读取 Unix socket 对端 UID（SO_PEERCRED）。
package reload

import (
	"net"
	"syscall"
)

func peerUID(conn net.Conn) (uint32, bool) {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, false
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return 0, false
	}
	var uid uint32
	var found bool
	if err := raw.Control(func(fd uintptr) {
		cred, err := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if err == nil {
			uid = cred.Uid
			found = true
		}
	}); err != nil {
		return 0, false
	}
	return uid, found
}
