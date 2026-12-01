#!/usr/bin/env bash
# 本脚本以固定 compose 配置运行 neca 容器。
# neca CLI wrapper: run the pinned Docker image with the production compose file.
set -euo pipefail

if [[ "${1:-}" == "tui" ]]; then
  echo "[ERR] neca tui 仅支持宿主机安装；Docker wrapper 不支持 TUI。" >&2
  exit 3
fi

compose_args=(-f /opt/ipsec/docker-compose.neca.yml)
run_args=(--rm)
if [ ! -t 0 ]; then
  run_args+=(-T)
fi
if [ -n "${NECA_LANG:-}" ]; then
  run_args+=(-e "NECA_LANG=${NECA_LANG}")
fi

exec docker compose "${compose_args[@]}" run "${run_args[@]}" neca "$@"
