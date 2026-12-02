#!/usr/bin/env bash
# Install host-native neca and necat from prebuilt release assets.
# Usage: sudo scripts/install-necat.sh [asset-dir]
set -euo pipefail

if [[ "$EUID" -ne 0 ]]; then
  echo "[ERR] run as root: sudo $0 [asset-dir]" >&2
  exit 3
fi

DIST="${1:-dist}"
case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "[ERR] unsupported architecture: $(uname -m)" >&2; exit 3 ;;
esac

NECA="$DIST/neca-linux-$ARCH"
NECAT="$DIST/necat-linux-$ARCH"
for file in "$NECA" "$NECAT"; do
  if [[ ! -f "$file" ]]; then
    echo "[ERR] missing asset: $file" >&2
    exit 3
  fi
done

install -d -m 0755 /usr/local/libexec/neca
install -m 0755 "$NECAT" /usr/local/libexec/neca/necat
install -m 0755 "$NECA" /usr/local/bin/neca
chown root:root /usr/local/bin/neca /usr/local/libexec/neca /usr/local/libexec/neca/necat

/usr/local/bin/neca tui --help >/dev/null
/usr/local/libexec/neca/necat --version >/dev/null
printf '[OK]   installed neca and necat (%s)\n' "$ARCH"
