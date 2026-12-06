// 本文件提供 Phase 1 面板的内存数据；不连接 core、不读写真实文件。
export const platforms = [
  { id: "ss", name: "strongSwan", ca: true },
  { id: "op", name: "OpenVPN", ca: true },
  { id: "wg", name: "WireGuard", ca: false }
];

export const roots = [
  {
    key: "backupRoot",
    label: "storage.backupRoot",
    path: "/srv/neca/backups",
    entries: [
      { name: "nightly-2026-12-06.tar.gz", kind: "file", status: "READY", perm: "-rw-r--r--", owner: "neca", group: "neca", size: "248 MB", modified: "2026-12-06 08:17" },
      { name: "weekly-2026-12-01.tar.gz", kind: "file", status: "READY", perm: "-rw-r--r--", owner: "neca", group: "neca", size: "246 MB", modified: "2026-12-01 03:00" },
      { name: "before-rotation.tar.gz", kind: "file", status: "READY", perm: "-rw-r--r--", owner: "neca", group: "neca", size: "239 MB", modified: "2026-11-28 19:42" },
      { name: "daily", kind: "folder", status: "FOLDER", perm: "drwxr-xr-x", owner: "neca", group: "neca", size: "-", modified: "2026-12-06 09:00" },
      { name: "exports", kind: "folder", status: "FOLDER", perm: "drwxr-xr-x", owner: "neca", group: "neca", size: "-", modified: "2026-11-27 10:12" }
    ]
  },
  {
    key: "importRoot",
    label: "storage.importRoot",
    path: "/srv/neca/imports",
    entries: [
      { name: "cert.pem", kind: "file", status: "READY", perm: "-rw-r--r--", owner: "neca", group: "neca", size: "2.1 KB", modified: "2026-12-06 08:02" },
      { name: "key.pem", kind: "file", status: "READY", perm: "-rw-------", owner: "neca", group: "neca", size: "1.7 KB", modified: "2026-12-06 08:02" },
      { name: "client.p12", kind: "file", status: "READY", perm: "-rw-------", owner: "neca", group: "neca", size: "4.2 KB", modified: "2026-12-05 16:22" },
      { name: "incoming", kind: "folder", status: "FOLDER", perm: "drwx------", owner: "neca", group: "neca", size: "-", modified: "2026-12-05 16:20" }
    ]
  },
  {
    key: "exportRoot",
    label: "storage.exportRoot",
    path: "/srv/neca/exports",
    entries: [
      { name: "strongswan-ca-bundle.pem", kind: "file", status: "READY", perm: "-rw-r--r--", owner: "neca", group: "neca", size: "3.8 KB", modified: "2026-12-06 09:10" },
      { name: "openvpn-profile.ovpn", kind: "file", status: "READY", perm: "-rw-r--r--", owner: "neca", group: "neca", size: "7.1 KB", modified: "2026-12-06 09:10" },
      { name: "crl.pem", kind: "file", status: "READY", perm: "-rw-r--r--", owner: "neca", group: "neca", size: "1.2 KB", modified: "2026-12-06 09:12" }
    ]
  }
];

export const credentials = [
  { name: "alice@edge-01", code: "ss", platform: "strongSwan", gen: "G2", expires: "2026-12-14", days: "12d", status: "ISSUED", serial: "4A:9C:71:2E:00:88", fingerprint: "4A:9C:71:2E:00:88:16:B3" },
  { name: "vpn-laptop-07", code: "ss", platform: "strongSwan", gen: "G2", expires: "2026-12-21", days: "19d", status: "ISSUED", serial: "8F:2A:91:C0:40:12", fingerprint: "8F:2A:91:C0:40:12:AA:31" },
  { name: "lab-router-2", code: "wg", platform: "WireGuard", gen: "-", expires: "2026-12-27", days: "25d", status: "ISSUED", serial: "-", fingerprint: "WG:PEER:7A:22" },
  { name: "ops@bastion-02", code: "ss", platform: "strongSwan", gen: "G2", expires: "2027-03-02", days: "86d", status: "ISSUED", serial: "6B:12:99:04:AA:10", fingerprint: "6B:12:99:04:AA:10:33:C2" },
  { name: "dev-macbook", code: "op", platform: "OpenVPN", gen: "G2", expires: "2027-04-18", days: "133d", status: "ISSUED", serial: "3D:71:0A:9E:20:08", fingerprint: "3D:71:0A:9E:20:08:9C:11" },
  { name: "legacy-gw", code: "ss", platform: "strongSwan", gen: "G1", expires: "2026-11-02", days: "expired", status: "REVOKED", serial: "21:0D:47:AA:19:02", fingerprint: "21:0D:47:AA:19:02:71:04" }
];

export const caByPlatform = {
  ss: {
    name: "VPN Root CA 2026", gen: "G2", subject: "VPN Root CA 2026", fingerprint: "A4:9C:71:2E:00:88:16:B3:5F:22:7C:99:B1:48:0E",
    validFrom: "2026-11-18", validUntil: "2027-11-18", key: "ECDSA P-384", serial: "8F:2A:91:C0:40:12", crlDays: "12 days", crlNext: "2026-12-18", published: "2026-12-06 09:52", revoked: "2",
    generations: [{ id: "G2", state: "ACTIVE", name: "VPN Root CA 2026", meta: "expires 2027-11-18" }, { id: "G1", state: "RETIRED", name: "VPN Root CA 2024", meta: "retired 2026-10-31" }],
    trust: [{ name: "strongSwan CA bundle", detail: "server/ca-bundle.pem · 2 certs", state: "READY" }, { name: "OpenVPN client trust", detail: "p12 + chain · G2", state: "READY" }]
  },
  op: {
    name: "OpenVPN Root CA 2026", gen: "G2", subject: "OpenVPN Root CA 2026", fingerprint: "B8:71:2C:0E:44:91:20:AA:10:77:3E:80:99:6C:12:01",
    validFrom: "2026-11-18", validUntil: "2027-11-18", key: "ECDSA P-384", serial: "71:0A:9E:20:08:3D", crlDays: "12 days", crlNext: "2026-12-18", published: "2026-12-06 09:52", revoked: "3",
    generations: [{ id: "G2", state: "ACTIVE", name: "OpenVPN Root CA 2026", meta: "expires 2027-11-18" }, { id: "G3", state: "PREPARED", name: "OpenVPN Root CA 2028", meta: "not deployed" }, { id: "G1", state: "RETIRED", name: "OpenVPN Root CA 2024", meta: "retired 2026-10-31" }],
    trust: [{ name: "OpenVPN client trust", detail: "p12 + chain · G2", state: "READY" }, { name: "server trust", detail: "ca-bundle.pem · 2 certs", state: "READY" }]
  }
};

export const runtimeByPlatform = {
  ss: { metrics: [["CLIENTS", "18", "STRONGSWAN"], ["CONNECTIONS", "06", "ACTIVE"], ["POOLS", "03", "CONFIGURED"], ["CRLS", "02", "VALID"]], source: "STRONGSWAN SWANCTL · SNAPSHOT 12:39:58", rows: [["alice@edge-01", "10.8.0.14", "UP", "12:39:51", "OK"], ["bob@edge-01", "10.8.0.22", "UP", "12:39:48", "OK"], ["vpn-laptop-07", "10.8.1.7", "UP", "12:38:12", "OK"], ["lab-router-2", "10.8.1.31", "IDLE", "11:04:02", "EXPIRING"], ["ops@bastion-02", "10.8.0.41", "UP", "12:39:39", "OK"]] },
  op: { metrics: [["CLIENTS", "12", "CONNECTED"], ["CONNECTIONS", "08", "ACTIVE"], ["POOLS", "02", "CONFIGURED"], ["CRL", "01", "VALID"]], source: "OPENVPN STATUS · SNAPSHOT 12:39:58", rows: [["alice@edge-01", "10.8.0.14", "UP", "12:39:51", "G2"], ["bob@edge-01", "10.8.0.22", "UP", "12:39:48", "G2"], ["lab-router-2", "10.8.1.31", "IDLE", "11:04:02", "G2"], ["ops@bastion-02", "10.8.0.41", "UP", "12:39:39", "G2"], ["vpn-laptop-07", "10.8.1.7", "DOWN", "12:38:12", "G2"]] },
  wg: { metrics: [["PEERS", "24", "CONFIGURED"], ["HANDSHAKES", "18", "ACTIVE"], ["INTERFACES", "01", "UP"], ["TRANSFER", "4.2 GB", "RX / TX"]], source: "WG SHOW · SNAPSHOT 12:39:58 · NO CA", rows: [["edge-01", "203.0.113.14:51820", "4s", "1.8 GB", "10.8.0.14/32"], ["laptop-07", "198.51.100.7:51820", "22s", "640 MB", "10.8.0.22/32"], ["lab-router-2", "192.0.2.31:51820", "3m", "2.1 GB", "10.8.1.31/32"], ["bastion-02", "203.0.113.41:51820", "8s", "1.2 GB", "10.8.0.41/32"], ["legacy-gw", "-", "-", "0 B", "-"]] }
};

export const auditEvents = [
  ["12:41:08", "ISSUE", "ss", "alice@edge-01", "ISSUED", "root"],
  ["11:08:44", "REVOKE", "wg", "lab-router-2", "REVOKED", "root"],
  ["09:52:11", "CRL REFRESH", "ss", "strongSwan / ikev2", "UPDATED", "system"],
  ["08:17:03", "BACKUP CREATE", "-", "nightly-2026-12-06", "VERIFIED", "root"],
  ["07:44:29", "CA STATUS", "op", "openvpn / client", "OK", "web"],
  ["06:12:51", "LOGIN", "-", "admin@console", "SUCCESS", "admin"],
  ["02:31:07", "ISSUE", "op", "vpn-laptop-07", "ISSUED", "root"],
  ["00:12:40", "RELOAD", "ss", "strongSwan", "OK", "system"]
];

export const logs = [
  ["2026-12-05T18:00:00Z", "INFO", "cert.issue", "platform=ss credential=alice"],
  ["2026-12-05T18:01:00Z", "WARN", "cert.revoke", "platform=ss credential=lab-router-2"],
  ["2026-12-05T18:02:00Z", "ERROR", "cert.issue", "platform=ss reason=ca_unavailable"],
  ["2026-12-05T18:03:00Z", "INFO", "ca.backup", "platform=ss archive=nightly"],
  ["2026-12-05T18:04:00Z", "INFO", "ca.rotate.activate", "platform=ss generation=G3"],
  ["2026-12-05T18:05:00Z", "INFO", "reload", "platform=ss service=strongswan"],
  ["2026-12-05T18:06:00Z", "WARN", "ca.status", "platform=op generation=missing"],
  ["2026-12-05T18:07:00Z", "INFO", "ca.adopt", "platform=op"]
];

export const backupArchives = [
  { name: "nightly-2026-12-06.tar.gz", state: "VERIFIED", meta: "08:17 · SHA-256 match · 1,204 entries" },
  { name: "weekly-2026-12-01.tar.gz", state: "READY", meta: "03:00 · 1,198 entries" }
];

export const mockApi = {
  platforms,
  roots,
  credentials,
  ca(platform) { return caByPlatform[platform] || null; },
  runtime(platform) { return runtimeByPlatform[platform] || runtimeByPlatform.ss; },
  audit() { return auditEvents; },
  logs() { return logs; },
  backups() { return backupArchives; }
};
