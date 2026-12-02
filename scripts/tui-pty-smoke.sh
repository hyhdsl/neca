#!/usr/bin/env bash
# 本脚本在临时 PKI 上以 PTY 启动 neca tui，验证握手、列表渲染与退出；不接触生产数据。
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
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
export CONTAINER="neca-tui-smoke"
export DOCKER_BIN=false
export SERVER_ID="vpn.example.com"
export CA_CN="ExampleOrg VPN CA"
export ORG="ExampleOrg"
export DEFAULT_DAYS=365
export KEY_BITS=2048
export NECA_RELOAD_MODE=creds
export NECA_INSTALLERS=none
export NECA_P12_PROFILE=modern

mkdir -p /usr/local/libexec/neca
go build -o /tmp/neca-tui-smoke ./cmd/neca
go build -o /usr/local/libexec/neca/necat ./cmd/necat
install -m 0755 /tmp/neca-tui-smoke /usr/local/bin/neca

run_tui() {
  local rows="$1" cols="$2" term="$3" out
  out=$((sleep 1; printf '\r'; sleep 1; printf '\003') | TERM="$term" script -qec "stty rows $rows cols $cols; exec /usr/local/bin/neca tui" /dev/null)
  printf '%s' "$out" | grep -q 'TMP01'
  printf '%s' "$out" | grep -q 'TMP03'
  printf '[OK]   %s %sx%s\n' "$term" "$rows" "$cols"
}
run_tui 24 80 xterm-256color
run_tui 40 120 screen-256color
run_issue_tui() {
  local rows="$1" cols="$2" term="$3" out
  out=$((sleep 1; printf 'i'; sleep 1; printf '\033'; sleep 1; printf '\003') | TERM="$term" script -qec "stty rows $rows cols $cols; exec /usr/local/bin/neca tui" /dev/null)
  printf '%s' "$out" | grep -q '签发证书'
  printf '%s' "$out" | grep -q 'CN'
  printf '%s' "$out" | grep -q '▌'
  printf '[OK]   issue %s %sx%s\n' "$term" "$rows" "$cols"
}
run_issue_tui 24 80 xterm-256color
python3 scripts/tui-update-pty-check.py
python3 scripts/tui-about-pty-check.py
python3 scripts/tui-pty-resize.py
printf 'tui pty smoke ok (xterm/screen; 80x24/120x40; resize; update/picker; about)\n'
