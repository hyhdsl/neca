#!/usr/bin/env python3
# 作用：校验 neca GitHub Release 标题是否为稳定版 vX.Y.Z（与 tag 一致）。
# 用法：python3 scripts/check-release-policy.py release.json
# release.json 可由 gh api repos/OWNER/REPO/releases/tags/TAG 生成。

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

STABLE_TAG_RE = re.compile(r"^v[0-9]+\.[0-9]+\.[0-9]+$")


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
    errors: list[str] = []

    if not STABLE_TAG_RE.match(tag):
        errors.append(f"tag 必须是稳定版 vX.Y.Z，当前为 {tag!r}")
    if not STABLE_TAG_RE.match(title):
        errors.append(f"Release 标题必须是 vX.Y.Z，当前为 {title!r}")
    elif title != tag:
        errors.append(f"Release 标题必须等于 tag {tag}，当前为 {title!r}")

    if errors:
        print("[ERR] Release 标题检查失败：", file=sys.stderr)
        for item in errors:
            print(f"  - {item}", file=sys.stderr)
        return 1

    print(f"[OK]   Release {tag} 标题 vX.Y.Z 检查通过")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
