#!/usr/bin/env bash
# 作用：演练 necap schema v2（v1.7.3）到 v4（v2.0.0）的自动迁移、旧会话失效与回滚边界。
# 用法：OLD_BIN=v1.7.3 的 necap NEW_BIN=v2 的 necap NECA_BIN=neca lite 二进制 bash scripts/migration-drill.sh
# 说明：只在临时目录操作，不读取生产数据；失败时保留现场日志，成功时自动清理。
set -euo pipefail

OLD_BIN=${OLD_BIN:?请用 OLD_BIN 指定 v1.7.3 necap 二进制}
NEW_BIN=${NEW_BIN:?请用 NEW_BIN 指定 v2 necap 二进制}
NECA_BIN=${NECA_BIN:?请用 NECA_BIN 指定 neca lite 二进制}

ROOT=$(mktemp -d /tmp/neca-migrate.XXXXXX)
PASS="drill-only-password"
SOCK="$ROOT/necap.sock"
CFG="$ROOT/necap.json"
DB="$ROOT/necap.db"
KEY="$ROOT/master.key"
HASH="$ROOT/password.hash"
SNAP="$ROOT/snapshot"
LOG="$ROOT/necap.log"
PID=""
RESULT=PASS

cleanup() {
  set +e
  if [ -n "$PID" ]; then kill "$PID" 2>/dev/null; fi
  wait 2>/dev/null
  if [ "$RESULT" = "PASS" ]; then
    rm -rf "$ROOT"
  else
    echo "--- 保留现场: $ROOT ---"
    tail -40 "$LOG" 2>/dev/null || true
    tail -20 "$ROOT/old-on-v3.log" 2>/dev/null || true
  fi
}
trap cleanup EXIT

fail() { RESULT=FAIL; echo "FAIL: $*"; exit 1; }
json_field() { python3 -c 'import json,sys; print(json.load(sys.stdin).get(sys.argv[1],""))' "$1"; }
db_version() {
  python3 - "$1" <<'PY'
import sqlite3, sys
print(sqlite3.connect(sys.argv[1]).execute("PRAGMA user_version").fetchone()[0])
PY
}
necap_post() {
  curl -fsS --unix-socket "$SOCK" -H 'Content-Type: application/json' -X POST "http://necap$1" -d "$2"
}
start_server() {
  "$1" serve -config "$CFG" > "$LOG" 2>&1 &
  PID=$!
  for _ in $(seq 1 50); do
    if [ -S "$SOCK" ] && curl -fsS --unix-socket "$SOCK" "http://necap/v1/health" >/dev/null 2>&1; then return 0; fi
    if ! kill -0 "$PID" 2>/dev/null; then fail "服务启动失败: $1"; fi
    sleep 0.2
  done
  fail "等待 socket 超时: $1"
}
stop_server() {
  kill "$PID" 2>/dev/null || true
  wait "$PID" 2>/dev/null || true
  PID=""
}

mkdir -p "$ROOT"
printf '%s\n' "$PASS" | "$NECA_BIN" web hash-password > "$HASH"

echo "[1/8] 用 v1.7.3 初始化 schema v2 数据库"
"$OLD_BIN" init -config "$CFG" -rp-id localhost -rp-name drill \
  -origins "http://localhost:18080" -database "$DB" -master-key-file "$KEY" \
  -socket "$SOCK" -password-hash-file "$HASH" >/dev/null
[ "$(db_version "$DB")" = "2" ] || fail "初始化后 user_version 不是 2"

echo "[2/8] 旧版本登录（v1.7.3 无 Web 会话，仅验证凭据与策略）"
start_server "$OLD_BIN"
OLD_AUTH=$(necap_post /v1/auth/password "{\"username\":\"admin\",\"password\":\"$PASS\",\"requestId\":\"drill-v2\"}")
OLD_COMPLETE=$(printf '%s' "$OLD_AUTH" | json_field complete)
[ "$OLD_COMPLETE" = "True" ] || [ "$OLD_COMPLETE" = "true" ] || fail "v1.7.3 登录未完成"
OLD_TOKEN=$(printf '%s' "$OLD_AUTH" | json_field managementToken)
stop_server

echo "[3/8] 迁移前快照（VACUUM INTO，含 WAL 内容）"
mkdir -p "$SNAP"
python3 - "$DB" "$SNAP/necap.db" <<'PY'
import sqlite3, sys
src = sqlite3.connect(sys.argv[1])
src.execute("VACUUM INTO ?", (sys.argv[2],))
src.close()
PY
[ "$(db_version "$SNAP/necap.db")" = "2" ] || fail "快照不是 v2"

echo "[4/8] 用 v2.0.0 打开同一数据库（自动迁移）"
start_server "$NEW_BIN"
[ "$(db_version "$DB")" = "4" ] || fail "迁移后 user_version 不是 4"
python3 - "$DB" <<'PY'
import sqlite3, sys
db = sqlite3.connect(sys.argv[1])
status, builtin, sv = db.execute(
    "SELECT status, is_builtin, session_version FROM users WHERE username='admin'").fetchone()
assert status == "active", f"admin status={status!r}"
assert builtin == 1, f"admin is_builtin={builtin!r}"
assert sv == 1, f"admin session_version={sv!r} (迁移必须失效旧会话)"
groups = {row[0] for row in db.execute(
    "SELECT group_id FROM user_groups WHERE user_id=(SELECT id FROM users WHERE username='admin')")}
assert groups == {"administrator"}, f"admin groups={groups!r}"
fixed = {row[0] for row in db.execute("SELECT id FROM groups")}
assert fixed == {"read", "executor", "administrator"}, f"固定组={fixed!r}"
assert db.execute("SELECT name FROM sqlite_master WHERE type='table' AND name='user_rights'").fetchone()
assert db.execute("SELECT name FROM sqlite_master WHERE type='table' AND name='sessions'").fetchone()
PY

echo "[5/8] 迁移后旧密码仍可登录；迁移前会话必须失效"
NEW_AUTH=$(necap_post /v1/auth/password "{\"username\":\"admin\",\"password\":\"$PASS\",\"requestId\":\"drill-v3\"}")
NEW_TOKEN=$(printf '%s' "$NEW_AUTH" | json_field sessionToken)
[ -n "$NEW_TOKEN" ] || fail "迁移后登录未返回 sessionToken"
if [ -n "$OLD_TOKEN" ]; then
  OLD_CODE=$(curl -sS -o /dev/null -w '%{http_code}' --unix-socket "$SOCK" \
    -X POST -H "X-Neca-Session: $OLD_TOKEN" "http://necap/v1/admin/whoami")
  [ "$OLD_CODE" = "401" ] || fail "v1.7.3 旧令牌未被拒绝: HTTP $OLD_CODE"
else
  echo "[info] v1.7.3 未签发会话/管理令牌，跨版本令牌检查跳过（v3 会话为新增机制）"
fi
NEW_CODE=$(curl -sS -o /dev/null -w '%{http_code}' --unix-socket "$SOCK" \
  -X POST -H "X-Neca-Session: $NEW_TOKEN" "http://necap/v1/admin/whoami")
[ "$NEW_CODE" = "200" ] || fail "新会话 whoami 失败: HTTP $NEW_CODE"
stop_server

echo "[6/8] v1.7.3 二进制打开 v4 数据库必须拒绝"
set +e
timeout 10 "$OLD_BIN" serve -config "$CFG" > "$ROOT/old-on-v3.log" 2>&1
OLD_ON_V3=$?
set -e
[ "$OLD_ON_V3" -ne 0 ] || fail "v1.7.3 未拒绝 v4 数据库"
grep -q "schemaVersion=4" "$ROOT/old-on-v3.log" || fail "v1.7.3 拒绝信息缺少 schemaVersion=4"

echo "[7/8] 回滚：恢复快照后 v1.7.3 可启动并登录"
rm -f "$DB-wal" "$DB-shm"
cp "$SNAP/necap.db" "$DB"
[ "$(db_version "$DB")" = "2" ] || fail "恢复后 user_version 不是 2"
start_server "$OLD_BIN"
RB_AUTH=$(necap_post /v1/auth/password "{\"username\":\"admin\",\"password\":\"$PASS\",\"requestId\":\"drill-rollback\"}")
RB_COMPLETE=$(printf '%s' "$RB_AUTH" | json_field complete)
[ "$RB_COMPLETE" = "True" ] || [ "$RB_COMPLETE" = "true" ] || fail "回滚后 v1.7.3 登录失败"
stop_server

echo "[8/8] MIGRATION_DRILL_RESULT=PASS"
