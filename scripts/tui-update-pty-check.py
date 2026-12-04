#!/usr/bin/env python3
"""在临时 PKI 环境中验证 neca tui update 和文件选择窗口的启动、取消与退出。"""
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
        os.execv("/usr/local/bin/neca", ["neca", "tui", "update"])
    set_size(fd, 24, 80)
    time.sleep(1.0)
    data = drain(fd, 2.0)

    # F1 from update must reach 关于 via the maintenance row and Up.
    screen = drain(fd, 0.5)
    os.write(fd, b"\x1bOP")
    screen += drain(fd, 0.6)
    os.write(fd, b"G")
    screen += drain(fd, 0.3)
    os.write(fd, b"\x1b[A")
    screen += drain(fd, 0.3)
    os.write(fd, b"\r")
    screen += drain(fd, 2.5)
    if "关于 neca".encode() not in screen:
        sys.stderr.write("F1 G+Up from update did not reach about\n")
        return 1

    # F1 from about: maintenance, about, then update.
    screen = b""
    os.write(fd, b"\x1bOP")
    screen += drain(fd, 0.6)
    os.write(fd, b"G")
    screen += drain(fd, 0.3)
    os.write(fd, b"\x1b[A")
    screen += drain(fd, 0.3)
    os.write(fd, b"\x1b[A")
    screen += drain(fd, 0.3)
    os.write(fd, b"\r")
    screen += drain(fd, 2.0)
    if "更新方式".encode() not in screen:
        sys.stderr.write("F1 Up from about did not reach update\n")
        return 1

    # F1 from update: maintenance, about, then back to update.
    screen = b""
    os.write(fd, b"\x1bOP")
    screen += drain(fd, 0.6)
    os.write(fd, b"G")
    screen += drain(fd, 0.3)
    os.write(fd, b"\x1b[A")
    screen += drain(fd, 0.3)
    os.write(fd, b"\x1b[A")
    screen += drain(fd, 0.3)
    os.write(fd, b"\r")
    screen += drain(fd, 2.0)
    if "更新方式".encode() not in screen:
        sys.stderr.write("F1 Up from about did not return to update\n")
        return 1

    data = drain(fd, 0.5)
    os.write(fd, b"\r")
    data += drain(fd, 2.0)
    os.write(fd, b"\x1b")
    data += drain(fd, 1.0)
    os.write(fd, b"\x03")
    data += drain(fd, 3.0)
    _, status = os.waitpid(pid, 0)
    if not os.WIFEXITED(status) or os.WEXITSTATUS(status) != 0:
        sys.stderr.write("update TUI did not exit cleanly\n")
        return 1
    for needle in ("更新方式", "手动升级包", "已选文件"):
        if needle.encode() not in data:
            sys.stderr.write(f"update TUI missing {needle}\n")
            return 1
    print("[OK]   update/picker 80x24")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
