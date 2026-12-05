#!/usr/bin/env bash
# 本脚本在测试机用临时 CA 验证 v3 CLI 的顺序签发、并发签发、只读并发、续期、审计与 SQLite 完整性。
# 用法: BIN=/tmp/neca-v3 bash scripts/v3-stress.sh [COUNT] [CONC]
set -euo pipefail

BIN=${BIN:-/tmp/neca-v3}
COUNT=${1:-100}
CONC=${2:-10}
ROOT=$(mktemp -d /tmp/neca-stress.XXXXXX)
trap 'rm -rf "$ROOT"' EXIT

need() { command -v "$1" >/dev/null 2>&1 || { echo "missing $1" >&2; exit 2; }; }
need openssl
need python3

mkdir -p "$ROOT"
cat > "$ROOT/neca.json" <<EOF
{"schemaVersion":1,"storePath":"$ROOT/neca.db","audit":{"file":"$ROOT/audit.jsonl"},"language":"en-US"}
EOF

"$BIN" --config-dir "$ROOT" ca create --out "$ROOT/ca" --cn "Stress CA" --key-bits 2048 --yes >/dev/null
cat > "$ROOT/ss.json" <<EOF
{"schemaVersion":1,"platform":"ss","name":"stress-ss","layout":"swanctl","paths":{"caConf":"$ROOT/ca/openssl.cnf","caCert":"$ROOT/ca/ca.crt","caKey":"$ROOT/ca/ca.key","indexFile":"$ROOT/ca/index.txt","serialFile":"$ROOT/ca/serial","crlNumFile":"$ROOT/ca/crlnumber","clientsDir":"$ROOT/clients","crlFile":"$ROOT/ca/crl.pem","deployCrlDir":"$ROOT/deploy"},"instances":[{"id":"ikev2","service":"strongswan"}],"profiles":{"client":{"days":1,"keyBits":2048}},"exec":{"actions":{"reload":{"argv":["/bin/true"]}}}}
EOF
chmod 600 "$ROOT/neca.json" "$ROOT/ss.json"
"$BIN" --config-dir "$ROOT" ss ca adopt >/dev/null

echo "sequential COUNT=$COUNT"
for i in $(seq 1 "$COUNT"); do
  "$BIN" --config-dir "$ROOT" ss issue "seq-$i" --profile client >/dev/null
  if [ $((i % 10)) -eq 0 ]; then
    "$BIN" --config-dir "$ROOT" ss revoke "seq-$i" >/dev/null
  fi
done

echo "concurrent issues CONC=$CONC"
pids=()
for i in $(seq 1 "$CONC"); do
  ( "$BIN" --config-dir "$ROOT" ss issue "conc-$i" --profile client >/dev/null ) &
  pids+=("$!")
done
for pid in "${pids[@]}"; do
  wait "$pid"
done

echo "concurrent reads"
rpids=()
for i in $(seq 1 5); do
  ( for j in $(seq 1 10); do "$BIN" --config-dir "$ROOT" ss list >/dev/null; done ) &
  rpids+=("$!")
done
for pid in "${rpids[@]}"; do
  wait "$pid"
done

echo "renew"
for i in $(seq 1 9); do
  "$BIN" --config-dir "$ROOT" ss renew "seq-$i" --profile client >/dev/null
done

echo "verify"
python3 - "$ROOT/neca.db" "$ROOT/audit.jsonl" "$COUNT" "$CONC" <<'PY'
import json, sqlite3, sys
db, audit, count, conc = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
con = sqlite3.connect(db)
check = con.execute("PRAGMA integrity_check").fetchone()[0]
if check != "ok":
    raise SystemExit("sqlite integrity: " + check)
rows = con.execute("SELECT COUNT(*) FROM credentials").fetchone()[0]
if rows < count + conc:
    raise SystemExit(f"credentials={rows}, want >= {count + conc}")
con.close()
lines = 0
for line in open(audit, encoding="utf-8"):
    line = line.strip()
    if not line:
        continue
    json.loads(line)
    lines += 1
if lines < count + conc:
    raise SystemExit(f"audit lines={lines}, want >= {count + conc}")
print(f"integrity=ok credentials={rows} audit_lines={lines}")
PY

echo "STRESS_PASS COUNT=$COUNT CONC=$CONC"
