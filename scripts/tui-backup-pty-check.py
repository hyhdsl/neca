#!/usr/bin/env python3
"""在临时 PKI/GPG 环境中通过真实 TUI 验证 P4 备份创建与恢复。"""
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
            os.environ["NECA_LANG"] = "en-US"
            os.execvpe("/usr/local/bin/neca", ["neca", "tui"], os.environ)
        fcntl.ioctl(self.fd, termios.TIOCSWINSZ, struct.pack("HHHH", 30, 100, 0, 0))
        self.data = b""

    def read(self, timeout: float = 0.2) -> bytes:
        end = time.time() + timeout
        chunk_all = b""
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
            chunk_all += chunk
        self.data += chunk_all
        return chunk_all

    def wait_for(self, needle: str, timeout: float = 5.0) -> bool:
        end = time.time() + timeout
        while time.time() < end:
            if needle in strip(self.data):
                return True
            self.read(0.2)
        return False

    def send(self, data: bytes, wait: float = 0.25) -> None:
        os.write(self.fd, data)
        self.read(wait)

    def tail(self, limit: int = 5000) -> str:
        return strip(self.data)[-limit:]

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


def fail(msg: str, tui: Tui | None = None) -> int:
    sys.stderr.write(msg + "\n")
    if tui is not None:
        sys.stderr.write(tui.tail() + "\n")
    return 1


def wait_path(path: str, timeout: float) -> bool:
    end = time.time() + timeout
    while time.time() < end:
        if os.path.exists(path):
            return True
        time.sleep(0.2)
    return False


def go_create(fpr: str, archive: str) -> int:
    tui = Tui()
    try:
        if not tui.wait_for("Certificate status summary", 8):
            return fail("home screen not loaded", tui)
        tui.send(b"\x1bOP", 0.6)
        if not tui.wait_for("Quick navigation", 3):
            return fail("F1 navigation not opened", tui)
        for _ in range(13):
            tui.send(b"\x1b[B", 0.08)
        tui.send(b"\r", 0.7)
        if not tui.wait_for("Create encrypted backup", 4):
            return fail("create screen not opened", tui)
        tui.send(fpr.encode(), 0.2)
        tui.send(b"\r", 0.3)
        tui.send(os.path.dirname(archive).encode(), 0.2)
        tui.send(b"\r", 0.3)
        tui.send(os.path.basename(archive).encode(), 0.2)
        tui.send(b"\r", 0.7)
        if not tui.wait_for("Continue", 3):
            return fail("create confirmation not shown", tui)
        tui.send(b"y", 0.5)
        if not wait_path(archive, 25):
            return fail("encrypted archive was not created", tui)
        if not tui.wait_for("Operation complete", 25):
            return fail("create result not shown", tui)
        return 0
    finally:
        tui.close()


def go_restore(archive: str, target: str) -> int:
    tui = Tui()
    try:
        if not tui.wait_for("Certificate status summary", 8):
            return fail("home screen not loaded", tui)
        tui.send(b"\x1bOP", 0.6)
        if not tui.wait_for("Quick navigation", 3):
            return fail("F1 navigation not opened", tui)
        for _ in range(14):
            tui.send(b"\x1b[B", 0.08)
        tui.send(b"\r", 0.7)
        if not tui.wait_for("Restore encrypted backup", 4):
            return fail("restore screen not opened", tui)
        tui.send(archive.encode(), 0.2)
        tui.send(b"\r", 0.5)
        if not tui.wait_for("unpacked", 12):
            return fail("archive verification did not pass", tui)
        tui.send(b"\t", 0.2)
        tui.send(target.encode(), 0.2)
        tui.send(b"\r", 0.7)
        if not tui.wait_for("Continue", 3):
            return fail("restore confirmation not shown", tui)
        tui.send(b"y", 0.5)
        if not wait_path(target, 30):
            return fail("restore target was not created", tui)
        if not tui.wait_for("Operation complete", 30):
            return fail("restore result not shown", tui)
        return 0
    finally:
        tui.close()


def main() -> int:
    fpr = os.environ.get("NECA_P4_FPR", "").strip()
    archive = os.environ.get("NECA_P4_ARCHIVE", "").strip()
    target = os.environ.get("NECA_P4_TARGET", "").strip()
    if not fpr or not archive or not target:
        return fail("NECA_P4_FPR, NECA_P4_ARCHIVE and NECA_P4_TARGET are required")
    if os.path.exists(target):
        return fail(f"restore target already exists: {target}")
    rc = go_create(fpr, archive)
    if rc:
        return rc
    print("[OK]   backup create 100x30")
    rc = go_restore(archive, target)
    if rc:
        return rc
    print("[OK]   backup restore 100x30")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
