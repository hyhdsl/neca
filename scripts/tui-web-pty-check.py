#!/usr/bin/env python3
"""在临时配置上通过真实 TUI 验证 Web 空闲超时编辑与控制动作。"""
import fcntl
import os
import pty
import re
import select
import struct
import sys
import termios
import time


def strip(data: bytes) -> str:
    text = data.decode("utf-8", "replace")
    text = re.sub(r"\x1b\[[0-?]*[ -/]*[@-~]", "", text)
    text = re.sub(r"\x1b\][^\x07]*(?:\x07|\x1b\\)", "", text)
    text = re.sub(r"\x1b[@-_]", "", text)
    return text


class Tui:
    def __init__(self) -> None:
        self.pid, self.fd = pty.fork()
        if self.pid == 0:
            fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", 30, 100, 0, 0))
            os.environ["TERM"] = "xterm-256color"
            os.environ["NECA_LANG"] = "zh-CN"
            os.execvpe("/usr/local/bin/neca", ["neca", "tui"], os.environ)
        fcntl.ioctl(self.fd, termios.TIOCSWINSZ, struct.pack("HHHH", 30, 100, 0, 0))
        self.data = b""

    def read(self, timeout: float = 0.2) -> bytes:
        end = time.time() + timeout
        got = b""
        while time.time() < end:
            ready, _, _ = select.select([self.fd], [], [], max(0.0, end - time.time()))
            if not ready:
                break
            try:
                chunk = os.read(self.fd, 65536)
            except OSError:
                break
            if not chunk:
                break
            got += chunk
        self.data += got
        return got

    def wait_for(self, needle: str, timeout: float = 8.0) -> bool:
        end = time.time() + timeout
        while time.time() < end:
            if needle in strip(self.data):
                return True
            self.read(0.2)
        return False

    def send(self, data: bytes, wait: float = 0.25) -> None:
        os.write(self.fd, data)
        self.read(wait)

    def close(self) -> None:
        try:
            os.write(self.fd, b"\x03")
        except OSError:
            pass
        end = time.time() + 5
        while time.time() < end:
            pid, _ = os.waitpid(self.pid, os.WNOHANG)
            if pid:
                return
            self.read(0.1)
        try:
            os.kill(self.pid, 9)
            os.waitpid(self.pid, 0)
        except OSError:
            pass


def fail(msg: str, tui: Tui) -> int:
    sys.stderr.write(msg + "\n")
    sys.stderr.write(strip(tui.data)[-4000:] + "\n")
    return 1


def main() -> int:
    tui = Tui()
    try:
        if not tui.wait_for("证书状态摘要", 8):
            return fail("home screen not loaded", tui)
        tui.send(b"\x1bOP", 0.6)
        if not tui.wait_for("快速导航", 3):
            return fail("navigation not opened", tui)
        for _ in range(11):
            tui.send(b"\x1b[B", 0.08)
        tui.send(b"\r", 0.8)
        if not tui.wait_for("Web 状态", 4):
            return fail("Web screen not opened", tui)
        tui.send(b"i", 0.4)
        if not tui.wait_for("空闲超时（", 3):
            return fail("idle editor not opened", tui)
        tui.send(b"\x15", 0.2)
        for key in (b"4", b"5", b"m"):
            tui.send(key, 0.15)
        tui.send(b"\r", 0.6)
        tui.send(b"y", 0.5)
        if not tui.wait_for("操作完成", 20):
            return fail("idle action result not shown", tui)
        if not tui.wait_for("Web 空闲超时已设为", 3):
            return fail("idle action detail missing", tui)
        tui.send(b"\r", 1.0)
        if not tui.wait_for("Web 状态", 4):
            return fail("Web screen did not reload", tui)
        print("[OK]   web idle-timeout editor 100x30")
        return 0
    finally:
        tui.close()


if __name__ == "__main__":
    raise SystemExit(main())
