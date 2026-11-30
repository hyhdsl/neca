#!/usr/bin/env bash
# 作用：容器内多用户 Web E2E：necap 登录、能力矩阵、服务端越权拒绝、用户停用、限流隔离与可信代理启动校验。
set -euo pipefail

ROOT=$(mktemp -d /tmp/neca-v2e2e.XXXXXX)
PORT=18082
BASE="http://127.0.0.1:$PORT"
CFG="$ROOT/neca.json"
NECAP_CFG="$ROOT/necap.json"
NECAP_SOCK="$ROOT/necap.sock"
HELPER_SOCK="$ROOT/helper.sock"
PASS="e2e-only-password"
BIN="${BIN:-/src/dist}"
NECAP_PID=""
HELPER_PID=""

cleanup() {
  set +e
  [ -n "${NECAD_PID:-}" ] && kill "$NECAD_PID" 2>/dev/null
  [ -n "$HELPER_PID" ] && kill "$HELPER_PID" 2>/dev/null
  [ -n "$NECAP_PID" ] && kill "$NECAP_PID" 2>/dev/null
  [ -n "${FORWARD_PID:-}" ] && kill "$FORWARD_PID" 2>/dev/null
  wait 2>/dev/null
  echo "--- necad.log ---"; tail -30 "$ROOT/necad.log" 2>/dev/null || true
  echo "--- necap.log ---"; tail -10 "$ROOT/necap.log" 2>/dev/null || true
}
trap cleanup EXIT

fail() { echo "FAIL: $*"; exit 1; }
necap_post() { curl -fsS --unix-socket "$NECAP_SOCK" -H 'Content-Type: application/json' -X POST "http://necap$1" -d "$2"; }
json_get() { python3 -c 'import json,sys; print(json.load(sys.stdin).get(sys.argv[1],""))' "$1"; }
json_list() { python3 -c 'import json,sys; print(",".join(sorted(json.load(sys.stdin).get(sys.argv[1]) or [])))' "$1"; }
http_code() { curl -sS -o /dev/null -w '%{http_code}' "$@"; }

mkdir -p "$ROOT/pki/ca" "$ROOT/pki/crl" "$ROOT/clients" "$ROOT/meta" "$ROOT/archive" "$ROOT/exports" "$ROOT/downloads" "$ROOT/web-secrets"
printf 'dummy-ca\n' > "$ROOT/pki/ca.crt"
printf '%s\n' "$PASS" | "$BIN/neca-linux-amd64" web hash-password > "$ROOT/web-secrets/password.hash"
cat > "$CFG" <<JSON
{
  "schemaVersion": 2,
  "serverId": "e2e.localhost",
  "paths": {
    "pkiDir": "$ROOT/pki", "caCert": "$ROOT/pki/ca.crt", "caKey": "$ROOT/pki/ca.key",
    "caDbDir": "$ROOT/pki/ca", "indexFile": "$ROOT/pki/ca/index.txt",
    "crlNumFile": "$ROOT/pki/ca/crlnumber", "caConf": "$ROOT/pki/ca/openssl.cnf",
    "crlDir": "$ROOT/pki/crl", "crlFile": "$ROOT/pki/crl/ca.crl.pem",
    "clientsDir": "$ROOT/clients", "metaDir": "$ROOT/meta", "archiveDir": "$ROOT/archive",
    "exportDir": "$ROOT/exports", "lockFile": "$ROOT/pki/.lock"
  },
  "download": {"dir": "$ROOT/downloads", "ttl": "30m", "maxFiles": 50},
  "web": {"enabled": true, "listen": "127.0.0.1:$PORT", "readOnly": true, "idleTimeout": "30m", "adminCNs": [], "exportEnabled": true}
}
JSON

"$BIN/necap-linux-amd64" init -config "$NECAP_CFG" -rp-id localhost -rp-name "neca e2e" \
  -origins "http://localhost:$PORT" -database "$ROOT/necap.db" -master-key-file "$ROOT/master.key" \
  -socket "$NECAP_SOCK" -password-hash-file "$ROOT/web-secrets/password.hash" >/dev/null
"$BIN/necap-linux-amd64" serve -config "$NECAP_CFG" > "$ROOT/necap.log" 2>&1 &
NECAP_PID=$!
for _ in $(seq 1 50); do [ -S "$NECAP_SOCK" ] && break; sleep 0.2; done
test -S "$NECAP_SOCK"

NECA_CONFIG="$CFG" NECAP_SOCKET="$NECAP_SOCK" "$BIN/neca-web-helper-linux-amd64" -config "$CFG" -socket "$HELPER_SOCK" > "$ROOT/helper.log" 2>&1 &
HELPER_PID=$!
for _ in $(seq 1 50); do [ -S "$HELPER_SOCK" ] && break; sleep 0.2; done
test -S "$HELPER_SOCK"

NECA_CONFIG="$CFG" NECA_WEB_SESSION_KEY="AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" \
  NECA_WEB_HELPER_SOCKET="$HELPER_SOCK" NECA_NECAP_ENABLED=1 NECA_NECAP_USERNAME=admin \
  "$BIN/necad-linux-amd64" > "$ROOT/necad.log" 2>&1 &
NECAD_PID=$!
for _ in $(seq 1 80); do curl -fsS "$BASE/healthz" >/dev/null 2>&1 && break; sleep 0.2; done
curl -fsS "$BASE/healthz" >/dev/null

ADMIN_TOKEN=$(necap_post /v1/auth/password "{\"username\":\"admin\",\"password\":\"$PASS\",\"requestId\":\"e2e-admin\"}" | json_get sessionToken)
[ -n "$ADMIN_TOKEN" ] || fail "admin 登录未返回 sessionToken"
create_user() {
  curl -fsS --unix-socket "$NECAP_SOCK" -H 'Content-Type: application/json' -H "X-Neca-Session: $ADMIN_TOKEN" \
    -X POST "http://necap/v1/admin/users/create" \
    -d "{\"username\":\"$1\",\"password\":\"$PASS\",\"groups\":$2}" >/dev/null
}
create_user issuer '["cert-issue"]'
create_user viewer '["read-only"]'

login_as() {
  local user=$1
  local jar="$ROOT/jar-$user"
  local html csrf loc
  html=$(curl -fsS -c "$jar" -b "$jar" "$BASE/login")
  csrf=$(printf '%s' "$html" | python3 -c 'import re,sys; print(re.search(r"name=\"csrf_token\" value=\"([^\"]+)\"", sys.stdin.read()).group(1))')
  loc=$(curl -sS -c "$jar" -b "$jar" -D - -o /dev/null -X POST \
    --data-urlencode "csrf_token=$csrf" --data-urlencode "username=$user" --data-urlencode "password=$PASS" \
    "$BASE/login" | tr -d '\r' | awk -F': ' 'tolower($1)=="location"{print $2}')
  [ "$loc" = "/" ] || fail "$user 登录跳转异常: $loc"
}
caps_of() { curl -fsS -b "$1" "$BASE/api/v1/capabilities" | json_list capabilities; }
expect_code() {
  local want=$1 jar=$2 path=$3 got
  got=$(http_code -b "$jar" "$BASE$path")
  [ "$got" = "$want" ] || fail "$path 期望 $want，实际 $got"
}

echo "[1/7] 三个用户登录"
login_as admin
login_as issuer
login_as viewer

echo "[2/7] 能力矩阵"
[ "$(caps_of "$ROOT/jar-admin")" = "admin,delete,download,edit-user,issue,revoke,unrevoke,view" ] || fail "admin 能力异常: $(caps_of "$ROOT/jar-admin")"
[ "$(caps_of "$ROOT/jar-issuer")" = "download,issue,view" ] || fail "issuer 能力异常: $(caps_of "$ROOT/jar-issuer")"
[ "$(caps_of "$ROOT/jar-viewer")" = "view" ] || fail "viewer 能力异常: $(caps_of "$ROOT/jar-viewer")"

echo "[3/7] 服务端越权拒绝"
expect_code 200 "$ROOT/jar-viewer" /
expect_code 403 "$ROOT/jar-viewer" /downloads
expect_code 403 "$ROOT/jar-viewer" /settings/users
expect_code 200 "$ROOT/jar-issuer" /certs
expect_code 200 "$ROOT/jar-issuer" /downloads
expect_code 403 "$ROOT/jar-issuer" /settings/users
expect_code 200 "$ROOT/jar-admin" /settings/users
expect_code 403 "$ROOT/jar-viewer" /export/issued.csv
expect_code 200 "$ROOT/jar-admin" /export/issued.csv

echo "[4/7] 登录限流按 IP+用户名隔离"
html=$(curl -fsS -c "$ROOT/jar-bad" -b "$ROOT/jar-bad" "$BASE/login")
csrf=$(printf '%s' "$html" | python3 -c 'import re,sys; print(re.search(r"name=\"csrf_token\" value=\"([^\"]+)\"", sys.stdin.read()).group(1))')
for _ in $(seq 1 5); do
  curl -sS -o /dev/null -c "$ROOT/jar-bad" -b "$ROOT/jar-bad" -X POST \
    --data-urlencode "csrf_token=$csrf" --data-urlencode "username=issuer" --data-urlencode "password=wrong-password" "$BASE/login"
done
CODE=$(http_code -c "$ROOT/jar-bad" -b "$ROOT/jar-bad" -X POST \
  --data-urlencode "csrf_token=$csrf" --data-urlencode "username=issuer" --data-urlencode "password=$PASS" "$BASE/login")
[ "$CODE" = "429" ] || fail "issuer 应被限流，实际 $CODE"

echo "[5/7] 改组与停用立即失效（无缓存等待）"
user_id() {
  curl -fsS --unix-socket "$NECAP_SOCK" -H 'Content-Type: application/json' -H "X-Neca-Session: $ADMIN_TOKEN" \
    -X POST "http://necap/v1/admin/users" -d '{}' | python3 -c "import json,sys; print([u['id'] for u in json.load(sys.stdin)['users'] if u['username']=='$1'][0])"
}
VIEWER_ID=$(user_id viewer)
[ -n "$VIEWER_ID" ] || fail "未找到 viewer 用户 ID"
curl -fsS --unix-socket "$NECAP_SOCK" -H 'Content-Type: application/json' -H "X-Neca-Session: $ADMIN_TOKEN" \
  -X POST "http://necap/v1/admin/users/role" -d "{\"userId\":\"$VIEWER_ID\",\"role\":\"executor\",\"rights\":[\"issue\",\"download\"]}" >/dev/null
CODE=$(http_code -b "$ROOT/jar-viewer" "$BASE/")
case "$CODE" in 303|401|302) ;; *) fail "改组后旧会话未立即失效: $CODE" ;; esac
login_as viewer
[ "$(caps_of "$ROOT/jar-viewer")" = "download,issue,view" ] || fail "改组后能力未更新: $(caps_of "$ROOT/jar-viewer")"
ISSUER_ID=$(user_id issuer)
[ -n "$ISSUER_ID" ] || fail "未找到 issuer 用户 ID"
curl -fsS --unix-socket "$NECAP_SOCK" -H 'Content-Type: application/json' -H "X-Neca-Session: $ADMIN_TOKEN" \
  -X POST "http://necap/v1/admin/users/status" -d "{\"userId\":\"$ISSUER_ID\",\"status\":\"disabled\"}" >/dev/null
CODE=$(http_code -b "$ROOT/jar-issuer" "$BASE/")
case "$CODE" in 303|401|302) ;; *) fail "停用后旧会话未立即失效: $CODE" ;; esac

echo "[6/7] 可信代理未启用安全 Cookie 时必须拒绝启动"
kill "$NECAD_PID" 2>/dev/null || true
wait "$NECAD_PID" 2>/dev/null || true
NECAD_PID=""
set +e
NECA_CONFIG="$CFG" NECA_WEB_SESSION_KEY="AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" \
  NECA_WEB_HELPER_SOCKET="$HELPER_SOCK" NECA_NECAP_ENABLED=1 \
  NECA_WEB_TRUSTED_PROXIES=127.0.0.1/32 \
  timeout 5 "$BIN/necad-linux-amd64" > "$ROOT/necad-proxy.log" 2>&1
PROXY_CODE=$?
set -e
[ "$PROXY_CODE" -ne 0 ] || fail "可信代理缺少安全 Cookie 时 necad 未拒绝启动"
grep -q "安全 Cookie" "$ROOT/necad-proxy.log" || fail "拒绝信息缺少安全 Cookie 提示"

echo "[7/7] E2E_RESULT=PASS"

if [ "${E2E_KEEP_ALIVE:-0}" = "1" ]; then
  # 浏览器验收：重启被步骤 6 停止的 necad，并转发到 0.0.0.0 供宿主端口映射。
  NECA_CONFIG="$CFG" NECA_WEB_SESSION_KEY="AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA" \
    NECA_WEB_HELPER_SOCKET="$HELPER_SOCK" NECA_NECAP_ENABLED=1 NECA_NECAP_USERNAME=admin \
    "$BIN/necad-linux-amd64" >> "$ROOT/necad.log" 2>&1 &
  NECAD_PID=$!
  for _ in $(seq 1 80); do curl -fsS "$BASE/healthz" >/dev/null 2>&1 && break; sleep 0.2; done
  create_user browser-viewer '["read-only"]'
  create_user browser-issuer '["cert-issue"]'
  python3 /src/scripts/tcp-forward.py "${E2E_FORWARD_PORT:-18084}" "$PORT" &
  FORWARD_PID=$!
  echo "STACK_READY"
  while true; do sleep 3600; done
fi
