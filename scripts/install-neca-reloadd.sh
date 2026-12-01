#!/usr/bin/env bash
# 本脚本安装宿主机 neca reload broker；不修改容器，不启动 VPN。
# Install the host-side neca reload broker and its root-only systemd unit.
set -euo pipefail

if [[ ${EUID} -ne 0 ]]; then
  echo "[ERR] run as root" >&2
  exit 1
fi

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
binary="${repo_root}/dist/neca-reloadd-linux-amd64"
if [[ ! -x "${binary}" ]]; then
  binary="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/neca-reloadd-linux-amd64"
fi
container=""
docker_bin="/usr/bin/docker"
socket="/run/neca/reload.sock"
audit="/var/log/neca/reload-audit.jsonl"
allow_uid="0"
cooldown="1s"
timeout="60s"
start=0

usage() {
  cat <<'EOF'
Usage: install-neca-reloadd.sh --container NAME [options]
  --binary PATH       broker binary (default: dist/neca-reloadd-linux-amd64)
  --container NAME    VPN container name (required)
  --docker-bin PATH   docker executable (default: /usr/bin/docker)
  --socket PATH       broker Unix socket (default: /run/neca/reload.sock)
  --audit PATH        root-only audit log (default: /var/log/neca/reload-audit.jsonl)
  --allow-uid UID     allowed peer UID (default: 0)
  --cooldown DURATION minimum reload interval (default: 1s)
  --timeout DURATION  command timeout (default: 60s)
  --start             enable and start the service after installation
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --binary) binary="$2"; shift 2 ;;
    --container) container="$2"; shift 2 ;;
    --docker-bin) docker_bin="$2"; shift 2 ;;
    --socket) socket="$2"; shift 2 ;;
    --audit) audit="$2"; shift 2 ;;
    --allow-uid) allow_uid="$2"; shift 2 ;;
    --cooldown) cooldown="$2"; shift 2 ;;
    --timeout) timeout="$2"; shift 2 ;;
    --start) start=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "[ERR] unknown argument: $1" >&2; usage >&2; exit 2 ;;
  esac
done

if [[ -z "${container}" ]]; then
  echo "[ERR] --container is required" >&2
  exit 2
fi
if [[ ! "${container}" =~ ^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$ ]]; then
  echo "[ERR] invalid container name" >&2
  exit 2
fi
if [[ ! -x "${binary}" ]]; then
  echo "[ERR] broker binary not executable: ${binary}" >&2
  exit 1
fi
unit_src="${repo_root}/deploy/neca-reloadd.service"
if [[ ! -f "${unit_src}" ]]; then
  unit_src="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/neca-reloadd.service"
fi
if [[ ! -f "${unit_src}" ]]; then
  echo "[ERR] missing neca-reloadd.service" >&2
  exit 1
fi

install -m 0755 "${binary}" /usr/local/sbin/neca-reloadd
install -d -m 0700 /etc/neca
umask 077
{
  printf 'NECA_RELOADD_SOCKET=%s\n' "${socket}"
  printf 'NECA_RELOADD_DOCKER=%s\n' "${docker_bin}"
  printf 'NECA_RELOADD_CONTAINER=%s\n' "${container}"
  printf 'NECA_RELOADD_AUDIT=%s\n' "${audit}"
  printf 'NECA_RELOADD_ALLOW_UID=%s\n' "${allow_uid}"
  printf 'NECA_RELOADD_COOLDOWN=%s\n' "${cooldown}"
  printf 'NECA_RELOADD_TIMEOUT=%s\n' "${timeout}"
} > /etc/neca/reloadd.env
chmod 0600 /etc/neca/reloadd.env
install -m 0644 "${unit_src}" /etc/systemd/system/neca-reloadd.service
systemctl daemon-reload

if [[ "${start}" -eq 1 ]]; then
  systemctl enable --now neca-reloadd.service
  systemctl --no-pager --full status neca-reloadd.service || true
else
  echo "[OK] installed; start with: systemctl enable --now neca-reloadd.service"
fi
