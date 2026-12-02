#!/usr/bin/env bash
# 本脚本从 dist/ 的 neca/necat 二进制生成带 manifest 和 GPG 分离签名的更新包。
# 私钥不进入仓库；签名由本机 gpg-agent 或指定 GNUPGHOME 完成。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="${DIST:-$ROOT_DIR/dist}"
VERSION="${VERSION:-$(git -C "$ROOT_DIR" describe --tags --always --dirty)}"
ARCH="${ARCH:-$(uname -m)}"
SIGNER="${GPG_SIGNER:-}"
HOMEDIR="${GPG_HOMEDIR:-}"
PASSPHRASE="${GPG_PASSPHRASE:-}"
OUT="${OUT:-}"

usage() {
  echo "用法: VERSION=v2.2.0 GPG_SIGNER=<指纹> bash scripts/build-update-package.sh" >&2
  echo "可选环境变量: ARCH=amd64|arm64 DIST=dist OUT=/path/to/package.tar.gz GPG_HOMEDIR=/path GPG_PASSPHRASE=<仅 CI 使用>" >&2
  exit 2
}

case "$ARCH" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "[ERR] 不支持的架构: $ARCH" >&2; exit 3 ;;
esac
if [[ ! "$VERSION" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "[ERR] VERSION 必须是 vX.Y.Z 或 vX.Y.Z-suffix: $VERSION" >&2
  exit 2
fi
if [[ -z "$SIGNER" ]]; then
  echo "[ERR] 必须设置 GPG_SIGNER（发布签名密钥指纹）" >&2
  exit 2
fi
command -v gpg >/dev/null 2>&1 || { echo "[ERR] 缺少 gpg" >&2; exit 3; }
command -v sha256sum >/dev/null 2>&1 || { echo "[ERR] 缺少 sha256sum" >&2; exit 3; }
NECA="$DIST/neca-linux-$ARCH"
NECAT="$DIST/necat-linux-$ARCH"
for file in "$NECA" "$NECAT"; do
  [[ -f "$file" ]] || { echo "[ERR] 缺少二进制: $file" >&2; exit 3; }
done

TMP="$(mktemp -d)"
cleanup() { rm -rf "$TMP"; }
trap cleanup EXIT
cp "$NECA" "$TMP/neca"
cp "$NECAT" "$TMP/necat"
chmod 0644 "$TMP/neca" "$TMP/necat"
NECA_HASH="$(sha256sum "$TMP/neca" | awk '{print $1}')"
NECAT_HASH="$(sha256sum "$TMP/necat" | awk '{print $1}')"
printf '{"schema":1,"version":"%s","os":"linux","arch":"%s","files":{"neca":"%s","necat":"%s"}}\n' \
  "$VERSION" "$ARCH" "$NECA_HASH" "$NECAT_HASH" > "$TMP/manifest.json"

GPG_ARGS=(--batch --yes --armor --detach-sign --local-user "$SIGNER")
if [[ -n "$HOMEDIR" ]]; then
  GPG_ARGS+=(--homedir "$HOMEDIR")
fi
if [[ -n "$PASSPHRASE" ]]; then
  printf '%s' "$PASSPHRASE" | gpg "${GPG_ARGS[@]}" --pinentry-mode loopback --passphrase-fd 0 \
    --output "$TMP/manifest.json.asc" "$TMP/manifest.json"
else
  gpg "${GPG_ARGS[@]}" --output "$TMP/manifest.json.asc" "$TMP/manifest.json"
fi
GPG_VERIFY=(--batch --verify)
if [[ -n "$HOMEDIR" ]]; then
  GPG_VERIFY+=(--homedir "$HOMEDIR")
fi
gpg "${GPG_VERIFY[@]}" "$TMP/manifest.json.asc" "$TMP/manifest.json" >/dev/null

if [[ -z "$OUT" ]]; then
  OUT="$DIST/neca-update-linux-$ARCH.tar.gz"
fi
mkdir -p "$(dirname "$OUT")"
TMP_OUT="$OUT.tmp"
tar -czf "$TMP_OUT" -C "$TMP" manifest.json manifest.json.asc neca necat
mv "$TMP_OUT" "$OUT"
printf '[OK]   %s\n' "$OUT"
