#!/usr/bin/env python3
# 本脚本以简体中文语言包为参考，校验 CLI 翻译文件是否存在漏译、空值、占位符不一致或英文包残留中文。
from __future__ import annotations

import json
import re
import sys
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
LOCALE_DIRS = [
    ROOT / "internal" / "i18n" / "locales",
]
REFERENCE = "zh-CN.json"
FORMAT_RE = re.compile(r"%(?:\[(\d+)\])?([+#0\- ]*)(\d+)?(?:\.(\d+))?([A-Za-z%])")
HAN_RE = re.compile(r"[\u3400-\u4dbf\u4e00-\u9fff]")
CALL_RE = re.compile(r'i18n\.(T|NewError|WrapError)\("([^"]+)"')



def load_catalog(path: Path) -> dict[str, str]:
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        raise ValueError(f"{path}: 无法读取 JSON: {exc}") from exc
    if not isinstance(data, dict):
        raise ValueError(f"{path}: 顶层必须是 JSON 对象")
    for key, value in data.items():
        if not isinstance(key, str) or not isinstance(value, str):
            raise ValueError(f"{path}: key/value 必须是字符串: {key!r}")
    return data


def placeholders(value: str) -> Counter[str]:
    result: Counter[str] = Counter()
    for match in FORMAT_RE.finditer(value):
        verb = match.group(5)
        if verb and verb != "%":
            result[verb] += 1
    return result


def source_keys() -> set[str]:
    keys: set[str] = set()
    for path in (ROOT / "internal").rglob("*.go"):
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        for match in CALL_RE.finditer(text):
            kind, key = match.group(1), match.group(2)
            keys.add("error." + key if kind in {"NewError", "WrapError"} else key)
    keys.add("error.coded")
    return keys


def check_catalog_set(directory: Path) -> list[str]:
    errors: list[str] = []
    reference_path = directory / REFERENCE
    if not reference_path.is_file():
        return [f"{directory}: 缺少简体中文参考文件 {REFERENCE}"]
    try:
        reference = load_catalog(reference_path)
    except ValueError as exc:
        return [str(exc)]
    if not reference:
        return [f"{reference_path}: 参考语言包为空"]

    locale_files = sorted(path for path in directory.glob("*.json") if path.name != REFERENCE)
    if not locale_files:
        return [f"{directory}: 没有可校验的翻译文件（仅找到 {REFERENCE}）"]

    reference_keys = set(reference)
    used = source_keys()
    unused = sorted(k for k in reference_keys - used if not k.startswith("error."))
    if unused:
        errors.append(
            f"{directory}: {len(unused)} 个 key 未被 Go 源码引用: "
            + ", ".join(unused[:12])
            + (" ..." if len(unused) > 12 else "")
        )
    try:
        display = directory.relative_to(ROOT)
    except ValueError:
        display = directory
    print(f"[INFO] {display}: {REFERENCE} {len(reference_keys)} keys, {len(locale_files)} translations")
    for path in locale_files:
        try:
            catalog = load_catalog(path)
        except ValueError as exc:
            errors.append(str(exc))
            continue
        keys = set(catalog)
        missing = sorted(reference_keys - keys)
        extra = sorted(keys - reference_keys)
        if missing:
            errors.append(f"{path}: 缺少 {len(missing)} 个 key: {', '.join(missing[:12])}" + (" ..." if len(missing) > 12 else ""))
        if extra:
            errors.append(f"{path}: 多出 {len(extra)} 个 key: {', '.join(extra[:12])}" + (" ..." if len(extra) > 12 else ""))
        for key in sorted(reference_keys & keys):
            value = catalog[key]
            if not value.strip():
                errors.append(f"{path}: {key} 的译文为空")
                continue
            expected = placeholders(reference[key])
            actual = placeholders(value)
            if actual != expected:
                errors.append(
                    f"{path}: {key} 的占位符不一致（参考 {dict(expected)}，实际 {dict(actual)}）"
                )
            if path.name == "en-US.json" and HAN_RE.search(value):
                errors.append(f"{path}: {key} 仍包含中文字符，疑似漏译: {value!r}")
    return errors


def main() -> int:
    all_errors: list[str] = []
    for directory in LOCALE_DIRS:
        if not directory.is_dir():
            all_errors.append(f"{directory}: 语言包目录不存在")
            continue
        all_errors.extend(check_catalog_set(directory))

    if all_errors:
        print(f"[ERR]  i18n gate 未通过，共 {len(all_errors)} 个问题：", file=sys.stderr)
        for issue in all_errors:
            print(f"  - {issue}", file=sys.stderr)
        return 1
    print("[OK]   i18n gate 通过：所有翻译文件与 zh-CN 参考的 key、非空值和占位符一致")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
