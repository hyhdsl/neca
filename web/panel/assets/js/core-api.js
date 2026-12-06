// 本文件封装 Web 只读 core API；失败时由调用方保留 mock 数据。
async function get(path) {
  const res = await fetch(path, { cache: "no-store", credentials: "same-origin" });
  if (!res.ok) throw new Error("core " + res.status);
  return res.json();
}

export function platforms() {
  return get("/api/core/platforms");
}

export function credentials(platform) {
  return get("/api/core/credentials?platform=" + encodeURIComponent(platform));
}

export function ca(platform) {
  return get("/api/core/ca?platform=" + encodeURIComponent(platform));
}

export function status(platform) {
  return get("/api/core/status?platform=" + encodeURIComponent(platform));
}

export function runtime(platform) {
  return get("/api/core/runtime?platform=" + encodeURIComponent(platform));
}

export function audit() {
  return get("/api/core/audit");
}

export function backups() {
  return get("/api/core/backups");
}

export function roots() {
  return get("/api/core/roots");
}
