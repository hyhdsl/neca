#!/usr/bin/env bash
# 本脚本在一次性 dev 容器中安装 neca/necat、生成临时 PKI 并启动 necat TUI。
# 仅用于预览测试；宿主不可直接运行，避免覆盖生产二进制。
set -euo pipefail

if [ ! -f /.dockerenv ]; then
  echo "[ERR] 请在一次性 dev 容器中运行：" >&2
  echo "  docker compose run --rm -it dev bash scripts/tui-preview.sh" >&2
  exit 3
fi
if [ "$(id -u)" -ne 0 ]; then
  echo "[ERR] 预览脚本需要 dev 容器内的 root" >&2
  exit 3
fi
if [ ! -t 0 ] || [ ! -t 1 ]; then
  echo "[ERR] 需要交互式 TTY；请使用 docker compose run --rm -it" >&2
  exit 3
fi

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"
work=$(mktemp -d)
trap 'rm -rf "$work" /tmp/neca-preview' EXIT

bash testdata/gen-fixture.sh "$work"
export PKI_DIR="$work/pki"
export CA_CERT="$work/pki/ca.crt"
export CA_KEY="$work/pki/ca.key"
export CADB_DIR="$work/pki/ca"
export INDEX_FILE="$work/pki/ca/index.txt"
export CRLNUM_FILE="$work/pki/ca/crlnumber"
export CA_CONF="$work/pki/ca/openssl.cnf"
export CRL_DIR="$work/crl"
export CRL_FILE="$work/crl/ca.crl.pem"
export CLIENTS_DIR="$work/clients"
export META_DIR="$work/pki/meta"
export ARCHIVE_DIR="$work/pki/archive"
export EXPORT_DIR="$work/exports"
export NECA_DOWNLOAD_DIR="$work/downloads"
export NECA_LOCK_FILE="$work/pki/.lock"
export NECA_AUDIT_LOG="$work/audit.jsonl"
export CONTAINER="neca-tui-preview"
export DOCKER_BIN=false
export SERVER_ID="vpn.example.com"
export CA_CN="ExampleOrg VPN CA"
export ORG="ExampleOrg"
export DEFAULT_DAYS=365
export KEY_BITS=2048
export NECA_RELOAD_MODE=creds
export NECA_INSTALLERS=none
export NECA_P12_PROFILE=modern
export NECA_LANG=zh-CN
unset NECA_CONFIG

mkdir -p /usr/local/libexec/neca
go build -o /tmp/neca-preview ./cmd/neca
go build -o /usr/local/libexec/neca/necat ./cmd/necat
install -m 0755 /tmp/neca-preview /usr/local/bin/neca

printf '\n[INFO] 临时 PKI 预览窗口；Ctrl+C 退出，退出后容器和临时数据自动清理。\n\n'
/usr/local/bin/neca tui
