# Web API（实验性）

> **状态：实验性，不是稳定公开 API。** 端点、字段和认证方式可能随版本调整；
> 接口为实验性，不承诺第三方兼容；自动化前请先在测试环境验证。

## 适用范围

neca Web 面板提供一组管理员 JSON API，用于查询证书、验证 p12、管理下载和执行
issue/revoke/unrevoke/reissue。它使用**登录会话 Cookie + CSRF**，不是 Bearer Token
API；没有多用户/RBAC，也没有公开的 API Key。

**不要把帮助站点域名当作 API 地址。** `https://neca.nekobiglazyer.work` 是帮助文档；
Web 面板通常通过 SSH 隧道访问：

~~~text
http://127.0.0.1:18080
~~~

默认端口是 18080；若修改过 `web.listen`，按实际端口替换。

## 认证流程

API 需要管理员会话：

1. 先请求登录页，保存 Cookie 并读取隐藏的 `csrf_token`；
2. 提交密码和 CSRF token 到 `POST /login`；
3. 后续请求携带会话 Cookie；写请求额外带 `X-CSRF-Token`（值来自
   `neca_csrf` Cookie）。

### 登录并检查能力

~~~bash
BASE=http://127.0.0.1:18080
JAR=$(mktemp)

# 1. 取登录页与 CSRF cookie
LOGIN_HTML=$(curl -sS -c "$JAR" "$BASE/login")
CSRF=$(printf '%s' "$LOGIN_HTML" \
  | sed -n 's/.*name="csrf_token" value="\([^"]*\)".*/\1/p' | head -1)

# 2. 登录；密码从环境变量读取，避免进入 shell 历史
read -r -s -p 'password: ' NECA_WEB_PASSWORD; echo
curl -sS -b "$JAR" -c "$JAR" -X POST "$BASE/login" \
  --data-urlencode "csrf_token=$CSRF" \
  --data-urlencode "password=$NECA_WEB_PASSWORD" \
  -o /dev/null
unset NECA_WEB_PASSWORD

# 3. 登录后的 CSRF（用于写请求）
CSRF=$(awk '$6=="neca_csrf" {print $7}' "$JAR" | tail -1)

# 4. 查询能力
curl -sS -b "$JAR" "$BASE/api/v1/capabilities" | jq .
~~~

`capabilities` 中的关键字段：

~~~json
{
  "readOnly": true,
  "writable": false,
  "helper": { "available": true, "readOnly": true },
  "operations": ["read"]
}
~~~

只有 `readOnly=false`、helper 可用且 helper 自身不为只读时，写操作才可用。

## 端点

所有 `/api/v1/*` 都需要有效会话。写请求还需要 `X-CSRF-Token`。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/capabilities` | 只读/可写能力、helper 状态 |
| GET | `/api/v1/certs?q=&status=&expiry=` | 证书列表/搜索；`expiry=30\|60\|90` 只看对应到期窗口 |
| GET | `/api/v1/certs/{cn}` | 证书详情 |
| GET | `/api/v1/certs/{cn}/verify` | p12 验证结果 |
| GET | `/api/v1/downloads` | 下载列表 |
| GET | `/api/v1/downloads/{id}` | 下载文件 |
| GET | `/api/v1/downloads/{id}/signature` | 下载已签名 zip 的 `.asc` 分离签名 |
| POST | `/api/v1/certs` | 签发证书 |
| POST | `/api/v1/certs/{cn}/revoke` | 吊销 |
| POST | `/api/v1/certs/{cn}/unrevoke` | 恢复吊销 |
| POST | `/api/v1/certs/{cn}/reissue` | 重签 |

`expiry` 只返回未来窗口内到期的 `valid` 证书；非法值会被忽略。

已签名下载在列表中额外返回 `signerFingerprint` 与 `signatureId`；用 `signatureId` 请求 `/signature` 获取签名文件。签名者指纹来自 sidecar，接收者仍应使用独立取得的公钥执行 `gpg --verify`。

不支持 delete、package 或设置编辑。证书对象在导入后额外包含平铺的 `created`、`notBefore`、`importSource`；旧证书没有这些字段时省略，不作为有效性判断依据。

## 示例：签发

~~~bash
curl -sS -b "$JAR" \
  -H "X-CSRF-Token: $CSRF" \
  -H 'Content-Type: application/json' \
  -d '{
    "requestId": "demo-issue-001",
    "cn": "alice",
    "days": 365,
    "platforms": ["windows", "android"],
    "p12Profile": "compat"
  }' \
  "$BASE/api/v1/certs" | jq .
~~~

`requestId` 也可以放在 `X-Request-ID` 请求头。相同 ID 的重复请求会命中 helper 的
幂等缓存；缓存默认落盘到 `/run/neca/web-helper-cache.json`（0600，TTL 24h），
可由 `NECA_WEB_HELPER_CACHE_FILE` 覆盖，重启后仍保留（文件损坏时从空缓存重建）。

## 示例：吊销

~~~bash
curl -sS -b "$JAR" \
  -H "X-CSRF-Token: $CSRF" \
  -H 'Content-Type: application/json' \
  -d '{"requestId":"demo-revoke-001"}' \
  "$BASE/api/v1/certs/alice/revoke" | jq .
~~~

## 错误与限制

错误响应：

~~~json
{"error":{"code":"read_only","message":"Web 面板当前为只读模式"}}
~~~

常见状态码：

| 状态码 | 含义 |
|---|---|
| 400 | JSON/参数非法 |
| 401 | 未登录或会话过期 |
| 403 | CSRF 失败、只读或权限不足 |
| 409 | 前置条件冲突、requestId 冲突 |
| 500 | 审计写入失败 |
| 503 | helper 或写入依赖（审计/broker）不可用 |

- 会话默认空闲 30 分钟；绝对上限 24 小时。
- 登录失败有限流；API 不提供绕过登录的 Token。
- 没有 CORS 支持；脚本应在同源浏览器上下文或通过 SSH 隧道使用。
- 应用只绑回环，不允许直接监听 `0.0.0.0`；不要直接暴露 Web 端口。公网或普通内网访问必须由部署者在同一主机上用 TLS 反向代理转发到回环端口，并自行承担 TLS、访问控制、限流与审计责任。
- API 是管理员能力，等同高权限操作，需纳入审计和变更管理。
- 当前为实验性接口；如需长期集成，请先与维护者确认契约。

## 相关

- [Web 面板](web.md)
- [安全、权限与备份](security.md)
- [故障排查](troubleshooting.md)
