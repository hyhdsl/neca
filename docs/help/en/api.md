# Web API (experimental)

> **Status: experimental, not a stable public API.** Endpoints, fields and
> authentication methods may change between versions; the interface is experimental and
> third-party compatibility is not promised. Validate automation in a test environment
> first.

## Scope

The neca Web panel provides administrator JSON APIs for listing certificates, verifying
p12 files, managing downloads and running issue/revoke/unrevoke/reissue. It uses a
**login session cookie + CSRF**, not a Bearer token API; there is no multi-user RBAC and
no public API key.

**Do not use the help-site domain as the API address.**
`https://neca.nekobiglazyer.work` is the help documentation; the Web panel is normally
reached through an SSH tunnel:

~~~text
http://127.0.0.1:18080
~~~

The default port is 18080; if `web.listen` has been changed, use the actual port.

## Authentication flow

The API requires an administrator session:

1. Request the login page first, save the cookie and read the hidden `csrf_token`;
2. Submit the password and the CSRF token to `POST /login`;
3. Send the session cookie with later requests; write requests additionally carry
   `X-CSRF-Token` (value taken from the `neca_csrf` cookie).

### Log in and check capabilities

~~~bash
BASE=http://127.0.0.1:18080
JAR=$(mktemp)

# 1. Fetch the login page and the CSRF cookie
LOGIN_HTML=$(curl -sS -c "$JAR" "$BASE/login")
CSRF=$(printf '%s' "$LOGIN_HTML" \
  | sed -n 's/.*name="csrf_token" value="\([^"]*\)".*/\1/p' | head -1)

# 2. Log in; the password is read from an environment variable to keep it out of shell history
read -r -s -p 'password: ' NECA_WEB_PASSWORD; echo
curl -sS -b "$JAR" -c "$JAR" -X POST "$BASE/login" \
  --data-urlencode "csrf_token=$CSRF" \
  --data-urlencode "password=$NECA_WEB_PASSWORD" \
  -o /dev/null
unset NECA_WEB_PASSWORD

# 3. CSRF token after login (used by write requests)
CSRF=$(awk '$6=="neca_csrf" {print $7}' "$JAR" | tail -1)

# 4. Query capabilities
curl -sS -b "$JAR" "$BASE/api/v1/capabilities" | jq .
~~~

Key `capabilities` fields:

~~~json
{
  "readOnly": true,
  "writable": false,
  "helper": { "available": true, "readOnly": true },
  "operations": ["read"]
}
~~~

Write operations are available only when `readOnly=false`, the helper is available and
the helper itself is not read-only.

## Endpoints

Every `/api/v1/*` endpoint requires a valid session. Write requests also require
`X-CSRF-Token`.

| Method | Path | Description |
|---|---|---|
| GET | `/api/v1/capabilities` | Read-only/writable capability and helper status |
| GET | `/api/v1/certs?q=&status=&expiry=` | List/search certificates; `expiry=30\|60\|90` limits results to the matching expiry window |
| GET | `/api/v1/certs/{cn}` | Certificate detail |
| GET | `/api/v1/certs/{cn}/verify` | p12 verification result |
| GET | `/api/v1/downloads` | Download list |
| GET | `/api/v1/downloads/{id}` | Download a file |
| GET | `/api/v1/downloads/{id}/signature` | Download the `.asc` detached signature for a signed zip |
| POST | `/api/v1/certs` | Issue a certificate |
| POST | `/api/v1/certs/{cn}/revoke` | Revoke |
| POST | `/api/v1/certs/{cn}/unrevoke` | Unrevoke |
| POST | `/api/v1/certs/{cn}/reissue` | Reissue |

`expiry` only returns `valid` certificates that expire inside the future window; invalid
values are ignored.

Signed downloads additionally return `signerFingerprint` and `signatureId` in the list;
request `/signature` with the `signatureId` to fetch the signature file. The signer
fingerprint comes from the sidecar, and recipients should still run `gpg --verify` with a
public key obtained independently.

Delete, package and settings editing are not supported. After import, certificate objects
additionally contain the flat `created`, `notBefore` and `importSource` fields; legacy
certificates omit them, and they are not used to judge validity.

## Issue example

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

`requestId` may also be sent in the `X-Request-ID` header. Repeated requests with the same
ID hit the helper's idempotency cache; the cache is persisted by default to
`/run/neca/web-helper-cache.json` (0600, 24h TTL), can be overridden with
`NECA_WEB_HELPER_CACHE_FILE`, and survives a restart (a corrupt file is rebuilt from an
empty cache).

## Revoke example

~~~bash
curl -sS -b "$JAR" \
  -H "X-CSRF-Token: $CSRF" \
  -H 'Content-Type: application/json' \
  -d '{"requestId":"demo-revoke-001"}' \
  "$BASE/api/v1/certs/alice/revoke" | jq .
~~~

## Errors and limits

Error response:

~~~json
{"error":{"code":"read_only","message":"Web panel is currently in read-only mode"}}
~~~

Common status codes:

| Status code | Meaning |
|---|---|
| 400 | Invalid JSON or parameters |
| 401 | Not logged in or session expired |
| 403 | CSRF failure, read-only mode or insufficient permission |
| 409 | Precondition conflict, requestId conflict |
| 500 | Audit append failed |
| 503 | Helper or a write dependency (audit/broker) is unavailable |

- Sessions are idle for 30 minutes by default; the absolute limit is 24 hours.
- Login failures are rate-limited; the API offers no token that bypasses login.
- There is no CORS support; scripts must run in a same-origin browser context or through an
  SSH tunnel.
- The application binds to loopback only and is not allowed to listen on `0.0.0.0`; do
  not expose the Web port directly. Public or ordinary internal-network access must be
  forwarded by the deployer to the loopback port with a TLS reverse proxy on the same
  host, and the deployer assumes responsibility for TLS, access control, rate limiting and
  auditing.
- The API is an administrator capability equivalent to high-privilege operations and must
  be covered by audit and change management.
- The interface is experimental; before long-term integration, confirm the contract with
  the maintainers.

## Related

- [Web panel](web.md)
- [Security, permissions and backups](security.md)
- [Troubleshooting](troubleshooting.md)
