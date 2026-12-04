#!/usr/bin/env python3
"""在临时 PKI 上通过真实 TUI 验证 PEM 证书/私钥的单证书导入。"""
import fcntl, os, pty, re, select, struct, sys, termios, time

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
        end = time.time() + timeout; got = b""
        while time.time() < end:
            ready, _, _ = select.select([self.fd], [], [], max(0.0, end - time.time()))
            if not ready: break
            try: chunk = os.read(self.fd, 65536)
            except OSError: break
            if not chunk: break
            got += chunk
        self.data += got
        return got
    def wait_for(self, needle: str, timeout: float = 8.0) -> bool:
        end = time.time() + timeout
        while time.time() < end:
            if needle in strip(self.data): return True
            self.read(0.2)
        return False
    def send(self, data: bytes, wait: float = 0.25) -> None:
        os.write(self.fd, data); self.read(wait)
    def close(self) -> None:
        try: os.write(self.fd, b"\x03")
        except OSError: pass
        end = time.time() + 5
        while time.time() < end:
            pid, _ = os.waitpid(self.pid, os.WNOHANG)
            if pid: return
            self.read(0.1)
        try: os.kill(self.pid, 9); os.waitpid(self.pid, 0)
        except OSError: pass

def fail(msg: str, tui: Tui) -> int:
    sys.stderr.write(msg + "\n" + strip(tui.data)[-5000:] + "\n")
    return 1

def main() -> int:
    pki = os.environ.get("PKI_DIR", "")
    cn = os.environ.get("NECA_IMPORT_CN", "IMPORT01")
    cert = os.environ.get("NECA_IMPORT_CERT", "")
    key = os.environ.get("NECA_IMPORT_KEY", "")
    if not pki or not cert or not key:
        return fail("PKI_DIR/NECA_IMPORT_CERT/NECA_IMPORT_KEY missing", Tui())
    tui = Tui()
    try:
        if not tui.wait_for("证书状态摘要", 8): return fail("home not loaded", tui)
        tui.send(b"\x1bOP", 0.6)
        if not tui.wait_for("快速导航", 3): return fail("nav not opened", tui)
        tui.send(b"G", 0.4); tui.send(b"\r", 0.8)
        if not tui.wait_for("PKI 维护", 4): return fail("maintenance not opened", tui)
        tui.send(b"i", 0.6)
        if not tui.wait_for("导入证书", 4): return fail("import screen not opened", tui)
        tui.send(cn.encode(), 0.6)
        tui.send(b"\t", 0.2)
        tui.send(b" ", 0.3)
        tui.send(b"\t", 0.15); tui.send(b"\t", 0.15); tui.send(b"\t", 0.15)
        tui.send(cert.encode(), 0.3)
        tui.send(b"\t", 0.15)
        tui.send(key.encode(), 0.3)
        tui.send(b"\t", 0.15); tui.send(b"\t", 0.15); tui.send(b"\t", 0.15)
        tui.send(b"\r", 0.8)
        if not tui.wait_for("导入复核", 8): return fail("validation review not shown", tui)
        tui.send(b"\r", 0.8)
        if not tui.wait_for("已导入", 20): return fail("import result missing", tui)
        print("[OK]   import PEM certificate 100x30")
        return 0
    finally:
        tui.close()

if __name__ == "__main__":
    raise SystemExit(main())
