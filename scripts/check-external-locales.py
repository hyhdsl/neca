#!/usr/bin/env python3
# 本脚本校验 NECA 外部语言目录：JSON 结构、与内置参考的 key/占位符、同名冲突。
from __future__ import annotations

import argparse
import json
import os
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
REFERENCE = ROOT / "internal" / "i18n" / "locales" / "zh-CN.json"
BUILTIN_DIR = ROOT / "internal" / "i18n" / "locales"
MAX_BYTES = 1 << 20
FORMAT_RE = re.compile(r"%(?:\[(\d+)\])?([+#0\- ]*)(\d+)?(?:\.(\d+))?([A-Za-z%])")


def placeholders(value: str) -> dict[str, int]:
    result: dict[str, int] = {}
    for match in FORMAT_RE.finditer(value):
        verb = match.group(5)
        if verb and verb != "%":
            result[verb] = result.get(verb, 0) + 1
    return result


def load_json(path: Path) -> dict[str, str]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        raise ValueError("顶层必须是 JSON 对象")
    for key, value in data.items():
        if not isinstance(key, str) or not isinstance(value, str):
            raise ValueError(f"key/value 必须是字符串: {key!r}")
    return data


def main() -> int:
    parser = argparse.ArgumentParser(description="校验 NECA 外部语言目录")
    parser.add_argument("directory", nargs="?", default=os.environ.get("NECA_LOCALE_DIR", "/opt/neca/locales"))
    parser.add_argument("--strict", action="store_true", help="缺 key 也视为错误")
    args = parser.parse_args()
    directory = Path(args.directory)
    if not directory.is_dir():
        print(f"[ERR]  {directory} 不是目录", file=sys.stderr)
        return 1
    try:
        reference = load_json(REFERENCE)
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        print(f"[ERR]  无法读取参考语言包: {exc}", file=sys.stderr)
        return 1
    builtins = {p.stem for p in BUILTIN_DIR.glob("*.json")}
    errors: list[str] = []
    warnings: list[str] = []
    checked = 0
    for path in sorted(directory.glob("*.json")):
        if path.name.startswith("."):
            continue
        if path.is_symlink():
            warnings.append(f"{path.name}: 符号链接，运行时跳过")
            continue
        try:
            if path.stat().st_size > MAX_BYTES:
                errors.append(f"{path.name}: 超过 1 MiB，运行时跳过")
                continue
            catalog = load_json(path)
        except (OSError, ValueError, json.JSONDecodeError) as exc:
            errors.append(f"{path.name}: {exc}")
            continue
        checked += 1
        name = path.stem
        if name in builtins:
            warnings.append(f"{path.name}: 与内置语言同名，运行时以内置为准")
        missing = sorted(set(reference) - set(catalog))
        extra = sorted(set(catalog) - set(reference))
        if missing:
            text = f"{path.name}: 缺少 {len(missing)} 个 key: {', '.join(missing[:8])}"
            (errors if args.strict else warnings).append(text)
        if extra:
            errors.append(f"{path.name}: 多出 {len(extra)} 个 key: {', '.join(extra[:8])}")
        for key in sorted(set(reference) & set(catalog)):
            if not catalog[key].strip():
                errors.append(f"{path.name}: {key} 为空")
            elif placeholders(catalog[key]) != placeholders(reference[key]):
                errors.append(f"{path.name}: {key} 占位符不一致")
    for item in warnings:
        print(f"[WARN] {item}")
    for item in errors:
        print(f"[ERR]  {item}", file=sys.stderr)
    if errors:
        print(f"[ERR]  外部语言校验失败：{len(errors)} 个错误，{checked} 个文件", file=sys.stderr)
        return 1
    print(f"[OK]   外部语言校验通过：{checked} 个文件")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
