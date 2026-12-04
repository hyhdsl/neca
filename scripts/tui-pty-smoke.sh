#!/usr/bin/env bash
# 本脚本在临时 PKI 上以 PTY 启动 neca tui，验证握手、列表渲染与退出；不接触生产数据。
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"
work=$(mktemp -d)
archive="/tmp/neca-p4-backup-$$.tar.gz.gpg"
target="/tmp/neca-p4-restore-$$"
rm -f "$archive" "$archive.sha256"
rm -rf "$target"
trap 'rm -rf "$work"; rm -f "$archive" "$archive.sha256"; rm -rf "$target"' EXIT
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
export NECA_CONFIG="$work/neca.json"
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
export GNUPGHOME="$work/gnupg"
mkdir -m 700 "$GNUPGHOME"
gpg --batch --pinentry-mode loopback --passphrase '' \
  --quick-generate-key 'NECA P4 PTY Test' rsa2048 default 1d >/dev/null 2>&1
fpr=$(gpg --list-secret-keys --with-colons | awk -F: '/^fpr:/{print $10; exit}')
gpg --batch --pinentry-mode loopback --passphrase '' \
  --quick-add-key "$fpr" rsa2048 encr 1d >/dev/null 2>&1
export NECA_P4_FPR="$fpr"
export NECA_P4_ARCHIVE="$archive"
export NECA_P4_TARGET="$target"

mkdir -p /usr/local/libexec/neca
go build -o /tmp/neca-tui-smoke ./cmd/neca
go build -o /usr/local/libexec/neca/necat ./cmd/necat
install -m 0755 /tmp/neca-tui-smoke /usr/local/bin/neca
/usr/local/bin/neca config init >/dev/null
mkdir -p "$work/import"
openssl genrsa -out "$work/import/IMPORT01.key" 2048 >/dev/null 2>&1
openssl req -new -key "$work/import/IMPORT01.key" -subj "/C=CN/O=ExampleOrg/CN=IMPORT01" -out "$work/import/IMPORT01.csr" >/dev/null 2>&1
printf '%s\n' 'basicConstraints=critical,CA:FALSE' 'keyUsage=critical,digitalSignature,keyEncipherment' 'extendedKeyUsage=clientAuth' 'subjectAltName=DNS:vpn.example.com,DNS:IMPORT01' > "$work/import/IMPORT01.ext"
openssl x509 -req -in "$work/import/IMPORT01.csr" -CA "$work/pki/ca.crt" -CAkey "$work/pki/ca.key" -CAcreateserial -days 30 -sha256 -extfile "$work/import/IMPORT01.ext" -out "$work/import/IMPORT01.crt" >/dev/null 2>&1
export NECA_IMPORT_CN="IMPORT01"
export NECA_IMPORT_CERT="$work/import/IMPORT01.crt"
export NECA_IMPORT_KEY="$work/import/IMPORT01.key"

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
  out=$((sleep 1; printf 'i'; sleep 1; printf '\r'; sleep 0.5; printf '\033'; sleep 0.5; printf '\003') | TERM="$term" script -qec "stty rows $rows cols $cols; exec /usr/local/bin/neca tui" /dev/null)
  printf '%s' "$out" | grep -q '签发证书'
  printf '%s' "$out" | grep -q 'CN'
  printf '%s' "$out" | grep -q '▌'
  printf '[OK]   issue %s %sx%s\n' "$term" "$rows" "$cols"
}
run_issue_tui 24 80 xterm-256color
python3 scripts/tui-update-pty-check.py
python3 scripts/tui-about-pty-check.py
python3 scripts/tui-pty-resize.py
python3 scripts/tui-backup-pty-check.py
python3 scripts/tui-maintenance-pty-check.py
python3 scripts/tui-config-pty-check.py
python3 scripts/tui-web-pty-check.py
python3 scripts/tui-export-pty-check.py
python3 scripts/tui-import-pty-check.py
test -f "$archive"
test -f "$archive.sha256"
( cd "$(dirname "$archive")" && sha256sum -c "$(basename "$archive").sha256" ) >/dev/null
test -d "$target"
test "$(find "$target" -type f | wc -l)" -gt 0
if tar -tzf "$archive" >/dev/null 2>&1; then
  echo 'archive unexpectedly readable as plaintext tar' >&2
  exit 1
fi
printf 'tui pty smoke ok (xterm/screen; 80x24/120x40; resize; update/picker; about; backup create/restore; maintenance/index sync; config validate/path/migrate/export-env; web idle-timeout; export; import)\n'
