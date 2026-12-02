#!/usr/bin/env python3
"""在临时 PKI 上通过真实 PTY 验证 neca tui 的动态 resize 与 Ctrl+C 退出。"""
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
    time.sleep(1.0)
    os.write(fd, b"\r")
    first = drain(fd, 5.0)
    if b"TMP01" not in first:
        sys.stderr.write("TUI list did not render before resize\n")
        return 1
    set_size(fd, 40, 120)
    time.sleep(1.0)
    os.write(fd, b"\x03")
    rest = drain(fd, 3.0)
    _, status = os.waitpid(pid, 0)
    if not os.WIFEXITED(status) or os.WEXITSTATUS(status) != 0:
        sys.stderr.write("TUI did not exit cleanly after resize\n")
        return 1
    if not rest:
        sys.stderr.write("TUI produced no output after resize\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
