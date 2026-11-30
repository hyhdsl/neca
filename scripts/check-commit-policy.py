#!/usr/bin/env python3
# 作用：校验 neca 的 commit / PR 标题与正文是否满足简体中文 + English 双语的硬规则。
# 用法：
#   python3 scripts/check-commit-policy.py
#   python3 scripts/check-commit-policy.py --message-file .git/COMMIT_EDITMSG
#   python3 scripts/check-commit-policy.py --message "docs(x): 中文 / English"
#   python3 scripts/check-commit-policy.py --warn-only   # CI：输出警告但不阻断
# CI 中通过 GITHUB_EVENT_PATH / GITHUB_EVENT_NAME 读取 push 或 pull_request 事件。

from __future__ import annotations

import argparse
import json
import os
import re
import sys

TITLE_RE = re.compile(
    r"^(?:feat|fix|docs|chore|security|hotfix|release|refactor|test|build|ci|perf)"
    r"(?:\([^)]+\))?: .+ / .+$"
)
ZH_RE = re.compile(r"[\u3400-\u9fff]")
EN_RE = re.compile(r"[A-Za-z]")


def has_zh(text: str) -> bool:
    return bool(ZH_RE.search(text or ""))


def has_en(text: str) -> bool:
    return bool(EN_RE.search(text or ""))


def validate(title: str, body: str, source: str, warn_only: bool = False) -> bool:
    errors: list[str] = []
    clean_title = (title or "").strip()
    clean_body = (body or "").strip()

    if not clean_title:
        errors.append("标题为空")
    elif not TITLE_RE.match(clean_title):
        errors.append("标题格式必须为 type(scope): 中文摘要 / English summary")
    else:
        parts = clean_title.split(" / ", 1)
        if len(parts) != 2:
            errors.append("标题必须包含中文摘要 / English summary 两段")
        else:
            if not has_zh(parts[0]):
                errors.append("标题前半段必须包含简体中文")
            if not has_en(parts[1]):
                errors.append("标题后半段必须包含 English")

    if not clean_body:
        errors.append("正文为空；必须同时包含简体中文和 English")
    else:
        if not has_zh(clean_body):
            errors.append("正文必须包含简体中文")
        if not has_en(clean_body):
            errors.append("正文必须包含 English")

    if errors:
        if warn_only:
            # GitHub Actions 注解：在 PR/commit 页面显示警告，但不终止工作流。
            print(f"::warning title=提交与 PR 双语规范::{source} 不符合双语规范（仅警告，不阻断）")
            for item in errors:
                print(f"::warning::{source}: {item}")
            print(f"[WARN] {source} 不符合提交规范（warn-only）：", file=sys.stderr)
            for item in errors:
                print(f"  - {item}", file=sys.stderr)
            return True
        print(f"[ERR] {source} 不符合提交规范：", file=sys.stderr)
        for item in errors:
            print(f"  - {item}", file=sys.stderr)
        return False

    print(f"[OK]   {source} 双语标题与正文检查通过")
    return True


def split_message(message: str) -> tuple[str, str]:
    lines = message.splitlines()
    title = lines[0] if lines else ""
    body = "\n".join(lines[1:])
    return title, body


def read_event_message() -> tuple[str, str, str]:
    event_path = os.environ.get("GITHUB_EVENT_PATH")
    event_name = os.environ.get("GITHUB_EVENT_NAME", "")
    if not event_path:
        raise ValueError("GITHUB_EVENT_PATH 未设置；本地请使用 --message 或 --message-file")
    with open(event_path, "r", encoding="utf-8") as handle:
        event = json.load(handle)

    if event_name == "pull_request":
        pr = event.get("pull_request") or {}
        return str(pr.get("title") or ""), str(pr.get("body") or ""), "PR"
    if event_name == "push":
        commit = event.get("head_commit") or {}
        title, body = split_message(str(commit.get("message") or ""))
        return title, body, "HEAD commit"
    raise ValueError(f"不支持的事件类型：{event_name or 'unknown'}")


def main() -> int:
    parser = argparse.ArgumentParser(description="校验 neca commit/PR 双语规范")
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--message", help="完整提交消息（首行为标题）")
    group.add_argument("--message-file", help="包含提交消息的文件")
    parser.add_argument("--warn-only", action="store_true", help="不符合规范时只输出警告并返回 0（CI 使用）")
    args = parser.parse_args()

    try:
        if args.message is not None:
            title, body = split_message(args.message)
            source = "commit message"
        elif args.message_file:
            with open(args.message_file, "r", encoding="utf-8") as handle:
                title, body = split_message(handle.read())
            source = args.message_file
        else:
            title, body, source = read_event_message()
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        print(f"[ERR] 读取提交/PR 消息失败：{exc}", file=sys.stderr)
        return 2

    return 0 if validate(title, body, source, args.warn_only) else 1


if __name__ == "__main__":
    raise SystemExit(main())
