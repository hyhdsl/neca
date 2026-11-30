#!/usr/bin/env bash
# 作用：启动容器内 v2 测试栈并暴露端口，运行 Playwright 无头浏览器验收后清理。
set -euo pipefail

ROOT="E:/ipsec-cert-manager"
NAME="neca-browser-e2e"
PORT=18082
FORWARD_PORT=18084
BASE="http://127.0.0.1:$PORT"
EVIDENCE="${EVIDENCE_DIR:-E:/ipsec-cert-manager-private/evidence/browser-e2e}"
BROWSER="${BROWSER_PATH:-C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe}"
NODE="${NODE_BIN:-node}"

command -v "$NODE" >/dev/null || { echo "缺少 node"; exit 1; }
[ -d "$ROOT/dist/browser-e2e/node_modules/playwright-core" ] || {
  echo "缺少 playwright-core；请先执行：cd dist/browser-e2e && npm init -y && npm install playwright-core@1.49.1";
  exit 1
}
[ -x "$BROWSER" ] || { echo "找不到浏览器：$BROWSER"; exit 1; }
mkdir -p "$EVIDENCE"
cp "$ROOT/scripts/browser-e2e.mjs" "$ROOT/dist/browser-e2e/run.mjs"

cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; }
trap cleanup EXIT

docker rm -f "$NAME" >/dev/null 2>&1 || true
(cd "$ROOT" && docker compose run -d --rm --name "$NAME" -p "$PORT:18084" -e E2E_KEEP_ALIVE=1 -e E2E_FORWARD_PORT=18084 dev bash scripts/v2-e2e.sh >/dev/null)

for _ in $(seq 1 120); do
  if docker logs "$NAME" 2>&1 | grep -q STACK_READY; then
    ready=1
  fi
  if [ "${ready:-0}" = "1" ]; then break; fi
  sleep 1
done
[ "${ready:-0}" = "1" ] || { echo "测试栈未就绪"; docker logs "$NAME" 2>&1 | tail -30; exit 1; }

cd "$ROOT/dist/browser-e2e"
BASE="$BASE" E2E_PASS="e2e-only-password" BROWSER_PATH="$BROWSER" EVIDENCE_DIR="$EVIDENCE" "$NODE" run.mjs
echo "BROWSER_E2E_DONE evidence=$EVIDENCE"
