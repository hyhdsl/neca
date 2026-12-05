#!/usr/bin/env python3
# 本脚本扫描 app/cli3 中直接返回的、未走 i18n 语义错误的裸字符串。
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TARGETS = [ROOT / "internal" / "app", ROOT / "internal" / "cli3"]
PATTERN = re.compile(r'(?:fmt\.Errorf|errors\.New)\(\s*"((?:\\.|[^"])*)"')
ALLOW = ROOT / "scripts" / "i18n-raw-allowlist.txt"
HAN = re.compile(r"[\u4e00-\u9fff]")


def allowlist():
    if not ALLOW.exists():
        return []
    out = []
    for line in ALLOW.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if line and not line.startswith("#"):
            out.append(line)
    return out


def main():
    allowed = allowlist()
    bad = []
    for root in TARGETS:
        for path in sorted(root.rglob("*.go")):
            if path.name.endswith("_test.go"):
                continue
            rel = path.relative_to(ROOT).as_posix()
            for i, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
                m = PATTERN.search(line)
                if not m:
                    continue
                msg = m.group(1)
                if not (HAN.search(msg) or msg.startswith(("app.", "cli.", "store."))):
                    continue
                key = f"{rel}:{msg}"
                if any(key.startswith(a) for a in allowed):
                    continue
                bad.append((rel, i, msg))
    if bad:
        for rel, line, msg in bad:
            print(f"{rel}:{line}: raw error: {msg}")
        print(f"raw i18n errors: {len(bad)}", file=sys.stderr)
        return 1
    print("i18n raw-error scan: OK")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
