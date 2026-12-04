#!/usr/bin/env python3
"""在临时 PKI 环境中验证 F1 → 设置 → 关于页面的启动、渲染与退出。"""
import fcntl
import os
import pty
import select
import struct
import sys
import termios
import time


def set_size(fd: int, rows: int, cols: int) -> None:
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))


def drain(fd: int, timeout: float) -> bytes:
    data = b""
    end = time.time() + timeout
    while time.time() < end:
        ready, _, _ = select.select([fd], [], [], 0.1)
        if not ready:
            continue
        try:
            chunk = os.read(fd, 65536)
        except OSError:
            break
        if not chunk:
            break
        data += chunk
    return data


def main() -> int:
    os.environ["TERM"] = "xterm-256color"
    pid, fd = pty.fork()
    if pid == 0:
        set_size(0, 24, 80)
        os.execv("/usr/local/bin/neca", ["neca", "tui"])
    set_size(fd, 24, 80)
    data = drain(fd, 2.0)
    os.write(fd, b"\x1bOP")
    data += drain(fd, 0.5)
    os.write(fd, b"G")
    data += drain(fd, 0.3)
    os.write(fd, b"\x1b[A")
    data += drain(fd, 0.3)
    os.write(fd, b"\r")
    data += drain(fd, 2.5)
    os.write(fd, b"\x03")
    data += drain(fd, 3.0)
    _, status = os.waitpid(pid, 0)
    if not os.WIFEXITED(status) or os.WEXITSTATUS(status) != 0:
        sys.stderr.write("about TUI did not exit cleanly\n")
        return 1
    for needle in ("关于 neca", "仓库地址", "已安装", "necat", "https://github.com/hyhdsl/neca"):
        if needle.encode() not in data:
            sys.stderr.write(f"about TUI missing {needle}\n")
            return 1
    print("[OK]   about 80x24")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
