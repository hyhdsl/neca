#!/usr/bin/env bash
# 本脚本在测试机用真实 wg0 接口验证签发、reload、status 与吊销（需 root 与 wireguard 内核模块）。
# 用法: BIN=/tmp/neca-v3 bash scripts/v3-wg-real.sh
set -euo pipefail
BIN=${BIN:-/tmp/neca-v3}
ROOT=$(mktemp -d /tmp/wg-real.XXXXXX)
cleanup() { wg-quick down wg0 >/dev/null 2>&1 || true; rm -rf "$ROOT" /etc/wireguard/wg0.conf; }
trap cleanup EXIT
mkdir -p "$ROOT/clients" /etc/wireguard
wg genkey > "$ROOT/server.key"
wg pubkey < "$ROOT/server.key" > "$ROOT/server.pub"
chmod 600 "$ROOT/server.key"
cat > /etc/wireguard/wg0.conf <<CONF
[Interface]
PrivateKey = $(cat "$ROOT/server.key")
Address = 10.77.0.1/24
ListenPort = 51820
CONF
chmod 600 /etc/wireguard/wg0.conf
wg-quick up wg0
cat > "$ROOT/neca.json" <<JSON
{"schemaVersion":1,"storePath":"$ROOT/neca.db","audit":{"file":"$ROOT/audit.jsonl"},"language":"zh-CN"}
JSON
cat > "$ROOT/wg.json" <<JSON
{"schemaVersion":1,"platform":"wg","name":"wg-real","layout":"wg-quick","pool":"10.77.0.0/24","endpoint":"127.0.0.1:51820","paths":{"configFile":"/etc/wireguard/wg0.conf","serverPublicKey":"$ROOT/server.pub","clientsDir":"$ROOT/clients"},"instances":[{"id":"wg0","service":"wg-quick@wg0"}]}
JSON
chmod 600 "$ROOT/neca.json" "$ROOT/wg.json"
echo "== issue =="
$BIN --config-dir "$ROOT" wg issue dave
echo "== reload =="
$BIN --config-dir "$ROOT" wg reload
PEERS=$(wg show wg0 peers | wc -l)
echo "peers=$PEERS"
test "$PEERS" -eq 1
echo "== status =="
$BIN --config-dir "$ROOT" wg status
grep -q '# neca:name dave' /etc/wireguard/wg0.conf
echo "== revoke =="
$BIN --config-dir "$ROOT" wg revoke dave
PEERS=$(wg show wg0 peers | wc -l)
echo "peers_after_revoke=$PEERS"
test "$PEERS" -eq 0
echo "== status after =="
$BIN --config-dir "$ROOT" wg status
echo PASS
