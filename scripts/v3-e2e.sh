#!/usr/bin/env bash
# 本脚本在测试机用临时 CA 验证 v3 CLI 的 ss/op/wg 签发、吊销、CRL、.ovpn、peer、store 与 audit。
# 用法: BIN=/tmp/neca-v3 bash scripts/v3-e2e.sh
set -euo pipefail
BIN=${BIN:-/tmp/neca-v3}
ROOT=$(mktemp -d /tmp/neca-e2e.XXXXXX)
trap 'rm -rf "$ROOT"' EXIT
cd "$ROOT"
mkdir -p ca/newcerts clients opclients deploy opdeploy wgclients
: > ca/index.txt
printf '1000\n' > ca/serial
printf '1000\n' > ca/crlnumber
chmod 600 ca/index.txt ca/serial ca/crlnumber
cat > ca/openssl.cnf <<'CONF'
[ ca ]
default_ca = CA_default

[ CA_default ]
dir = __ROOT__/ca
database = $dir/index.txt
new_certs_dir = $dir/newcerts
certificate = $dir/ca.crt
private_key = $dir/ca.key
serial = $dir/serial
crlnumber = $dir/crlnumber
default_md = sha256
default_days = 365
default_crl_days = 30
policy = policy_any
x509_extensions = usr_cert

[ policy_any ]
commonName = supplied

[ usr_cert ]
basicConstraints = CA:FALSE
keyUsage = digitalSignature,keyEncipherment
extendedKeyUsage = clientAuth
CONF
sed -i "s|__ROOT__|$ROOT|g" ca/openssl.cnf
openssl req -x509 -newkey rsa:2048 -nodes -keyout ca/ca.key -out ca/ca.crt -days 2 -subj "/CN=Neca E2E CA" -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign"
chmod 600 ca/ca.key ca/openssl.cnf
printf 'TLS-CRYPT-E2E\n' > tls-crypt.key
chmod 600 tls-crypt.key
cat > neca.json <<JSON
{"schemaVersion":1,"storePath":"$ROOT/neca.db","audit":{"file":"$ROOT/audit.jsonl"},"language":"zh-CN"}
JSON
cat > ss.json <<JSON
{"schemaVersion":1,"platform":"ss","name":"e2e-ss","layout":"swanctl","paths":{"caConf":"$ROOT/ca/openssl.cnf","caCert":"$ROOT/ca/ca.crt","caKey":"$ROOT/ca/ca.key","indexFile":"$ROOT/ca/index.txt","serialFile":"$ROOT/ca/serial","crlNumFile":"$ROOT/ca/crlnumber","clientsDir":"$ROOT/clients","crlFile":"$ROOT/ca/ca.crl.pem","deployCrlDir":"$ROOT/deploy"},"instances":[{"id":"ikev2","service":"strongswan"}],"profiles":{"client":{"days":1,"keyBits":2048},"server":{"days":1,"keyBits":2048,"san":["vpn.example","127.0.0.1"]}},"exec":{"actions":{"reload":{"argv":["true"],"host":true},"connections":{"argv":["cat","$ROOT/conns.txt"],"host":true},"pools":{"argv":["cat","$ROOT/pools.txt"],"host":true}}}}
JSON
cat > op.json <<JSON
{"schemaVersion":1,"platform":"op","name":"e2e-op","layout":"easyrsa3","paths":{"caConf":"$ROOT/ca/openssl.cnf","caCert":"$ROOT/ca/ca.crt","indexFile":"$ROOT/ca/index.txt","serialFile":"$ROOT/ca/serial","crlNumFile":"$ROOT/ca/crlnumber","clientsDir":"$ROOT/opclients","crlFile":"$ROOT/ca/op.crl.pem","deployCrlDir":"$ROOT/opdeploy","tlsCryptKey":"$ROOT/tls-crypt.key"},"instances":[{"id":"tcp","service":"openvpn-tcp","proto":"tcp","port":443,"remote":"127.0.0.1","dev":"tap","status":{"argv":["cat","$ROOT/status.log"],"host":true}},{"id":"udp","service":"openvpn-udp","proto":"udp","port":1194,"remote":"127.0.0.1","dev":"tap","status":{"argv":["cat","$ROOT/status.log"],"host":true}}],"profiles":{"client":{"days":1,"keyBits":2048}},"exec":{"actions":{"reload":{"argv":["true"],"host":true},"connections":{"argv":["cat","$ROOT/conns.txt"],"host":true},"pools":{"argv":["cat","$ROOT/pools.txt"],"host":true}}}}
JSON
cat > wg0.conf <<'CONF'
[Interface]
PrivateKey = SERVERPRIVATE
Address = 10.66.0.1/24
ListenPort = 51820
CONF
printf 'SERVERPUB\n' > server.pub
chmod 600 wg0.conf server.pub
cat > wg.json <<JSON
{"schemaVersion":1,"platform":"wg","name":"e2e-wg","layout":"wg-quick","pool":"10.66.0.0/24","endpoint":"127.0.0.1:51820","dns":"1.1.1.1","keepalive":25,"paths":{"configFile":"$ROOT/wg0.conf","serverPublicKey":"$ROOT/server.pub","clientsDir":"$ROOT/wgclients"},"instances":[{"id":"wg0","service":"wg-quick@wg0"}],"exec":{"actions":{"reload":{"argv":["true"],"host":true},"connections":{"argv":["cat","$ROOT/conns.txt"],"host":true},"pools":{"argv":["cat","$ROOT/pools.txt"],"host":true}}}}
JSON
cat > status.log <<'CONF'
TITLE,OpenVPN 3
HEADER,CLIENT_LIST,Common Name,Real Address,Virtual Address,Bytes Received,Bytes Sent,Connected Since
CLIENT_LIST,dave,1.2.3.4:1234,10.8.0.2,100,200,2026-12-05 06:00:00
CONF
cat > conns.txt <<'CONF'
conn1: ikev2
  pools: pool1
  children:
    child1:
      local_ts: 10.0.0.0/24
      remote_ts: 10.8.0.0/24
CONF
cat > pools.txt <<'CONF'
pool: pool1
  base: 10.8.0.0/24
CONF
chmod 600 neca.json ss.json op.json wg.json status.log conns.txt pools.txt

echo "== ca adopt =="
NECA_CONFIG_DIR="$ROOT" $BIN ss ca adopt
$BIN --config-dir "$ROOT" ss ca status
$BIN --config-dir "$ROOT" ss ca backup --dir "$ROOT/backup"
test -f "$ROOT"/backup/*/manifest.json

echo "== ss list (empty) =="
$BIN --config-dir "$ROOT" ss list
echo "== ss issue =="
$BIN --config-dir "$ROOT" ss issue alice --profile client --days 1
echo "== ss server cert =="
$BIN --config-dir "$ROOT" ss issue gateway --server
openssl x509 -in "$ROOT/clients/gateway.crt" -noout -text | grep -q "TLS Web Server Authentication"
openssl x509 -in "$ROOT/clients/gateway.crt" -noout -text | grep -q "DNS:vpn.example"
echo "== external import =="
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$ROOT/ext.key" -out "$ROOT/ext.crt" -days 1 -subj "/CN=ext" >/dev/null 2>&1
chmod 600 "$ROOT/ext.key"
$BIN --config-dir "$ROOT" ss import --cert "$ROOT/ext.crt" --key "$ROOT/ext.key"
$BIN --config-dir "$ROOT" ss show ext >/dev/null
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$ROOT/ext2.key" -out "$ROOT/ext2.crt" -days 1 -subj "/CN=ext2" >/dev/null 2>&1
chmod 600 "$ROOT/ext2.key"
printf "testpass\n" > "$ROOT/pass.txt"
chmod 600 "$ROOT/pass.txt"
openssl pkcs12 -export -in "$ROOT/ext2.crt" -inkey "$ROOT/ext2.key" -out "$ROOT/ext2.p12" -passout file:"$ROOT/pass.txt" >/dev/null 2>&1
$BIN --config-dir "$ROOT" ss import --p12 "$ROOT/ext2.p12" --password-file "$ROOT/pass.txt" --name extp12
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$ROOT/ext3.key" -out "$ROOT/ext3.crt" -days 1 -subj "/CN=ext3" >/dev/null 2>&1
chmod 600 "$ROOT/ext3.key"
$BIN --config-dir "$ROOT" ss import --cert "$ROOT/ext3.crt" --key "$ROOT/ext3.key" --name dryext --dry-run
if $BIN --config-dir "$ROOT" ss revoke ext >/dev/null 2>&1; then echo "imported revoke should fail"; exit 1; fi
echo "== ca create/verify =="
$BIN ca create --out "$ROOT/newca" --cn "Neca New CA" --days 2 --key-bits 2048 --yes
$BIN ca verify --dir "$ROOT/newca"
openssl x509 -in "$ROOT/newca/ca.crt" -noout -text | grep -q "CA:TRUE"
$BIN ca create --out "$ROOT/newca-dry" --cn "Dry CA" --days 2 --key-bits 2048 --dry-run
test ! -d "$ROOT/newca-dry"
echo "== ss ca rotate prepare/status/crl + issue --ca-generation =="
$BIN --config-dir "$ROOT" ss ca rotate prepare --new-dir "$ROOT/newca" --yes
$BIN --config-dir "$ROOT" ss ca rotate status
$BIN --config-dir "$ROOT" ss issue rotated --profile client --ca-generation 2
$BIN --config-dir "$ROOT" ss list | grep -q rotated
openssl verify -CAfile "$ROOT/newca/ca.crt" "$ROOT/clients/rotated.crt"
if openssl verify -CAfile "$ROOT/ca/ca.crt" "$ROOT/clients/rotated.crt" >/dev/null 2>&1; then echo "new cert verified by old CA"; exit 1; fi
$BIN --config-dir "$ROOT" ss ca rotate crl --generation 1
OLD_CRL_HASH=$(sha256sum "$ROOT/ca/ca.crl.pem" | awk '{print $1}')
$BIN --config-dir "$ROOT" ss ca rotate crl --generation 2
openssl x509 -in "$ROOT/clients/rotated.crt" -noout -issuer | grep -q "Neca New CA"
test -f "$ROOT/newca/crl.pem"
$BIN --config-dir "$ROOT" ss revoke rotated --reason superseded
SERIAL=$(openssl x509 -in "$ROOT/clients/rotated.crt" -noout -serial | cut -d= -f2)
openssl crl -in "$ROOT/newca/crl.pem" -noout -text | grep -qi "$SERIAL"
test "$OLD_CRL_HASH" = "$(sha256sum "$ROOT/ca/ca.crl.pem" | awk '{print $1}')"
$BIN --config-dir "$ROOT" ss issue rotated2 --profile client --ca-generation 2
$BIN --config-dir "$ROOT" ss renew rotated2 --profile client
$BIN --config-dir "$ROOT" ss list | grep -q "rotated2-"
echo "== ss renew =="
OUT=$($BIN --config-dir "$ROOT" ss renew alice --profile client)
echo "$OUT"
NEW=$(echo "$OUT" | awk '$1=="RENEWED"{print $2}')
test -n "$NEW"
test -f "$ROOT/clients/$NEW.crt"
echo "== ss connections/pools =="
$BIN --config-dir "$ROOT" ss connections --sync
$BIN --config-dir "$ROOT" ss pools --sync
echo "== ss list/show =="
$BIN --config-dir "$ROOT" ss list
$BIN --config-dir "$ROOT" ss show "$NEW"
echo "== ss status =="
$BIN --config-dir "$ROOT" ss status
echo "== ss revoke/reload =="
$BIN --config-dir "$ROOT" ss revoke "$NEW" --reason keyCompromise
$BIN --config-dir "$ROOT" ss reload
test -f "$ROOT/ca/ca.crl.pem"
test -f "$ROOT/deploy/ca.crl.pem"

echo "== op issue/list =="
$BIN --config-dir "$ROOT" op issue bob --profile client --days 1
$BIN --config-dir "$ROOT" op list
ls -1 "$ROOT/opclients"
grep -q '<tls-crypt>' "$ROOT/opclients/bob-tcp.ovpn"
grep -q 'proto tcp' "$ROOT/opclients/bob-tcp.ovpn"
grep -q 'proto udp' "$ROOT/opclients/bob-udp.ovpn"
echo "== op clients =="
$BIN --config-dir "$ROOT" op clients --sync
$BIN --config-dir "$ROOT" op clients
echo "== op renew =="
OUT=$($BIN --config-dir "$ROOT" op renew bob --profile client)
echo "$OUT"
NEW=$(echo "$OUT" | awk '$1=="RENEWED"{print $2}')
test -n "$NEW"
test -f "$ROOT/opclients/$NEW-tcp.ovpn"
echo "== op revoke =="
$BIN --config-dir "$ROOT" op revoke "$NEW" --reason keyCompromise
test -f "$ROOT/ca/op.crl.pem"
test -f "$ROOT/opdeploy/crl.pem"

echo "== ss crls =="
$BIN --config-dir "$ROOT" ss crls

echo "== wg list/issue =="
$BIN --config-dir "$ROOT" wg list
$BIN --config-dir "$ROOT" wg issue carol
$BIN --config-dir "$ROOT" wg list
test -f "$ROOT/wgclients/carol.conf"
grep -q "Address = 10.66.0.2/32" "$ROOT/wgclients/carol.conf"
grep -q "# neca:name carol" "$ROOT/wg0.conf"
$BIN --config-dir "$ROOT" wg status
$BIN --config-dir "$ROOT" wg revoke carol
if grep -q "# neca:name carol" "$ROOT/wg0.conf"; then echo "wg revoke failed"; exit 1; fi
$BIN --config-dir "$ROOT" wg issue dave

echo "== full backup =="
$BIN --config-dir "$ROOT" backup create --out "$ROOT/neca-backup.tar.gz"
$BIN --config-dir "$ROOT" backup verify --file "$ROOT/neca-backup.tar.gz"
test -s "$ROOT/neca-backup.tar.gz"

echo "== ca staged restore =="
$BIN --config-dir "$ROOT" ss ca restore --file "$ROOT/neca-backup.tar.gz" --out "$ROOT/restored-ca"
$BIN ca verify --dir "$ROOT/restored-ca"
test -f "$ROOT/restored-ca/ca.crt"
test -f "$ROOT/restored-ca/ca.key"

echo "== staged restore =="
$BIN --config-dir "$ROOT" backup restore --file "$ROOT/neca-backup.tar.gz" --out "$ROOT/restored"
test -f "$ROOT/restored/config/ss.json"
test -f "$ROOT/restored/restore-map.json"

echo "== in-place restore after config damage =="
printf '{}' > "$ROOT/ss.json"
$BIN --config-dir "$ROOT" backup restore --file "$ROOT/neca-backup.tar.gz" --in-place --yes
$BIN --config-dir "$ROOT" ss list >/dev/null

echo "== composite read-only =="
$BIN --config-dir "$ROOT" ss+op+wg list --json > "$ROOT/composite.json"
python3 - "$ROOT/composite.json" <<'PY'
import json, sys
d=json.load(open(sys.argv[1]))
assert d["ok"] is True
assert d["platforms"] == ["ss","op","wg"], d
seen={row["platform"] for row in d["data"]}
assert seen == {"ss","op","wg"}, d
print("composite list:", sorted(seen), "rows", len(d["data"]))
PY
$BIN --config-dir "$ROOT" ss+op status >/dev/null
if $BIN --config-dir "$ROOT" ss+op issue should-not-work >/dev/null 2>&1; then echo "composite write must fail"; exit 1; fi


python3 - "$ROOT" <<'PY'
import sqlite3, sys, os
root=sys.argv[1]
con=sqlite3.connect(os.path.join(root,"neca.db"))
print("credentials:", con.execute("select name,status from credentials order by name").fetchall())
print("artifacts:", con.execute("select type from artifacts order by type").fetchall())
print("events:", con.execute("select count(*) from reload_events").fetchone()[0])
print("wg_peers:", con.execute("select name,status,allowed_ip from wg_peers").fetchall())
print("ca_authorities:", con.execute("select platform,subject from ca_authorities").fetchall())
PY
echo "audit-lines: $(wc -l < "$ROOT/audit.jsonl")"
$BIN logs convert --file "$ROOT/audit.jsonl" --color never > "$ROOT/logs.txt"
grep -q '\[INFO\]' "$ROOT/logs.txt"
echo "logs-convert: $(wc -l < "$ROOT/logs.txt")"
$BIN logs export --file "$ROOT/audit.jsonl" --out "$ROOT/audit.log"
grep -q '\[INFO\]' "$ROOT/audit.log"
test "$(stat -c %a "$ROOT/audit.log")" = "600"
echo "logs-export: $(wc -l < "$ROOT/audit.log")"
echo "PASS"
