#!/usr/bin/env python3
# 作用：校验 neca GitHub Release 的版本、标题/正文双语、资产与脱敏规则。
# 用法：python3 scripts/check-release-policy.py release.json
# release.json 可由 gh api repos/OWNER/REPO/releases/tags/TAG 生成。

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

STABLE_TAG_RE = re.compile(r"^v[0-9]+\.[0-9]+\.[0-9]+$")
ZH_RE = re.compile(r"[\u3400-\u9fff]")
EN_RE = re.compile(r"[A-Za-z]")
REQUIRED_ASSETS = {
    "neca-linux-amd64",
    "neca-linux-arm64",
    "necad-linux-amd64",
    "necad-linux-arm64",
    "neca-web-helper-linux-amd64",
    "neca-web-helper-linux-arm64",
    "necap-linux-amd64",
    "necap-linux-arm64",
    "checksums.txt",
    "checksums.txt.asc",
    "neca-gpg-key.asc",
}
SENSITIVE_PATTERNS = (
    ("私钥块", re.compile(r"-----BEGIN (?:RSA |OPENSSH |EC |PGP )?PRIVATE KEY-----")),
    ("GitHub token", re.compile(r"\bghp_[A-Za-z0-9]{20,}\b")),
    ("GitHub fine-grained token", re.compile(r"\bgithub_pat_[A-Za-z0-9_]{20,}\b")),
    ("AWS access key", re.compile(r"\bAKIA[0-9A-Z]{16}\b")),
    ("Slack token", re.compile(r"\bxox[baprs]-[A-Za-z0-9-]{10,}\b")),
)


def has_zh(text: str) -> bool:
    return bool(ZH_RE.search(text or ""))


def has_en(text: str) -> bool:
    return bool(EN_RE.search(text or ""))


def main() -> int:
    if len(sys.argv) != 2:
        print("用法：python3 scripts/check-release-policy.py release.json", file=sys.stderr)
        return 2

    path = Path(sys.argv[1])
    try:
        with path.open("r", encoding="utf-8") as handle:
            data = json.load(handle)
    except (OSError, json.JSONDecodeError) as exc:
        print(f"[ERR] 读取 Release JSON 失败：{exc}", file=sys.stderr)
        return 2

    tag = str(data.get("tag_name") or "")
    title = str(data.get("name") or "")
    body = str(data.get("body") or "")
    errors: list[str] = []

    if not STABLE_TAG_RE.match(tag):
        errors.append(f"tag 必须是稳定版 vX.Y.Z，当前为 {tag!r}")
    if tag not in title and tag not in body:
        errors.append("Release 标题或正文必须包含版本 tag")
    if not has_zh(title) or not has_en(title):
        errors.append("Release 标题必须同时包含简体中文和 English")
    if not body.strip():
        errors.append("Release 正文为空")
    else:
        if not has_zh(body):
            errors.append("Release 正文必须包含简体中文")
        if not has_en(body):
            errors.append("Release 正文必须包含 English")
    if data.get("prerelease"):
        errors.append("稳定 Release 不得标记为 prerelease")

    assets = {str(item.get("name") or "") for item in (data.get("assets") or [])}
    missing = sorted(REQUIRED_ASSETS - assets)
    if missing:
        errors.append("缺少发布资产：" + ", ".join(missing))

    combined = title + "\n" + body
    for label, pattern in SENSITIVE_PATTERNS:
        if pattern.search(combined):
            errors.append(f"Release 标题/正文疑似包含{label}，请脱敏")

    if errors:
        print("[ERR] Release 策略检查失败：", file=sys.stderr)
        for item in errors:
            print(f"  - {item}", file=sys.stderr)
        return 1

    print(f"[OK]   Release {tag} 版本、双语、资产与脱敏检查通过")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
