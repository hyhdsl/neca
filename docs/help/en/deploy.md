# Deploying from Scratch (by Platform)

> This page is for administrators deploying neca for the first time. Commands are organized in small one-step segments; each step states its purpose, the result you should see, and the failure checks.
>
> The flow in this page was verified on Debian 12 with the neca v3.1.1 Release; the examples use test1, test2 and test3. Example paths and domains are placeholders and must be replaced with your own environment.

## How to Read This Page

- Complete Chapter 0, common preparation, first.
- Choose only the platform you actually use: strongSwan, OpenVPN or WireGuard.
- For each platform, read the whole flow first, then run the commands one by one; do not copy the whole page at once.
- The final configuration JSON is at the end of each platform chapter, for direct comparison and editing.
- CA rotation is still experimental; v3.1.0 had a retire fingerprint gap; v3.1.1 fixes it, but retiring an old CA is still recommended only after you confirm old certificates have migrated.

## 0. Common Preparation

### 0.1 Confirm the System and Permissions

**Purpose**: confirm you are on a supported Linux environment and know whether later commands need root.

**Run**:

~~~bash
id
cat /etc/os-release
uname -a
~~~

**Expected**:

- Linux;
- the current user is root, or you have working sudo;
- at least a few GB of free disk space.

**If it fails**: if this is not Linux, neca v3.1 does not apply; if disk space is insufficient, clean up or expand it first.

### 0.2 Create the Base Directories

**Purpose**: separate the configuration, CA, client and backup directories up front so permissions are not mixed together.

**Run**:

~~~bash
install -d -m 0700 /etc/neca
install -d -m 0700 /etc/neca/clients
install -d -m 0700 /etc/neca/pki
install -d -m 0700 /var/lib/neca
install -d -m 0700 /var/log/neca
install -d -m 0700 /var/backups/neca
~~~

**Expected**: the directories are created with mode 700.

**If it fails**: use sudo when a regular user cannot create them; do not make the configuration directory world-readable.

### 0.3 Install neca Dependencies

**Purpose**: install OpenSSL and the platform tools. neca's SQLite is compiled into the binary, so no SQLite service needs to be installed.

Choose commands for the platform you actually use; do not run all of them.

**strongSwan**:

~~~bash
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y strongswan strongswan-swanctl openssl ca-certificates
~~~

**OpenVPN**:

~~~bash
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y openvpn openssl ca-certificates
~~~

**WireGuard**:

~~~bash
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y wireguard-tools openssl ca-certificates
~~~

**Optional inspection tool**:

~~~bash
apt-get install -y sqlite3
~~~

sqlite3 is only for inspecting the database by hand; it is not a neca runtime dependency.

**Expected**: the commands exit with code 0 and openssl is available.

**If it fails**: confirm the distribution package repositories are reachable; on RHEL-family distributions replace apt-get with dnf.

### 0.4 Install the neca Release

**Purpose**: use a verified Release binary rather than copying an executable from an unknown source.

**Run**:

~~~bash
cd /root
curl -fLO https://github.com/hyhdsl/neca/releases/download/v3.1.1/neca-linux-amd64
curl -fLO https://github.com/hyhdsl/neca/releases/download/v3.1.1/checksums.txt
curl -fLO https://github.com/hyhdsl/neca/releases/download/v3.1.1/checksums.txt.asc
curl -fLO https://github.com/hyhdsl/neca/releases/download/v3.1.1/neca-gpg-key.asc
~~~

**Purpose**: verify the files. checksums verifies that the download is complete, and GPG verifies that checksums was signed by the neca release key.

~~~bash
sha256sum -c checksums.txt
gpg --batch --import neca-gpg-key.asc
gpg --verify checksums.txt.asc checksums.txt
~~~

**Expected**:

~~~text
neca-linux-amd64: OK
gpg: Good signature
~~~

**If it fails**: if sha256 does not match, download again; if GPG fails, do not install and check whether the wrong checksums/signature was downloaded.

Install and confirm the version:

~~~bash
install -m 0755 neca-linux-amd64 /usr/local/bin/neca
neca --version
~~~

**Expected**:

~~~text
neca v3.1.1 ... linux/amd64
~~~

### 0.5 Write the Global neca.json Config

**Purpose**: tell neca where the metadata database, audit log and backups live.

Create the file first:

~~~bash
install -m 0600 /path/to/examples/config/neca.json /etc/neca/neca.json
chmod 600 /etc/neca/neca.json
chown root:root /etc/neca/neca.json
~~~

Final configuration:

~~~json
{
  "schemaVersion": 1,
  "storePath": "/var/lib/neca/neca.db",
  "audit": {
    "file": "/var/log/neca/audit.jsonl",
    "maxBytes": 10485760,
    "keep": 5,
    "maxAgeDays": 90,
    "maxTotalBytes": 104857600
  },
  "backup": {
    "dir": "/var/backups/neca"
  },
  "language": "zh-CN"
}
~~~

Field purposes:

- schemaVersion: configuration format version, currently 1;
- storePath: the SQLite metadata file;
- audit.file: the JSONL audit file;
- audit.maxBytes/keep/maxAgeDays/maxTotalBytes: audit rotation and retention;
- backup.dir: the default backup directory;
- language: zh-CN, zh-TW or en-US.

**If it fails**: if it reports config.insecure_permissions, run chmod 600; if it reports config.invalid_json, check the syntax with python3 -m json.tool.

## 1. strongSwan

### 1.1 Create the CA

**Purpose**: generate a test CA first; later client certificates are all issued by it.

**Run**:

~~~bash
install -d -m 0700 /etc/neca/pki/ss
install -d -m 0700 /etc/neca/pki/ss/trust /etc/neca/pki/ss/trust/crl
install -d -m 0700 /etc/neca/clients/ss
neca ca create \
  --out /etc/neca/pki/ss/gen-1 \
  --cn "neca ss test CA 1" \
  --days 365 \
  --key-bits 2048 \
  --yes
~~~

**Expected**: it prints the CA subject, fingerprint (omitted in the example), expiry time and DIR.

**If it fails**: a non-empty output directory is rejected; first confirm the path holds no old files.

### 1.2 Write ss.json

**Purpose**: tell neca where to find the CA, the client directory, the CRL and the swanctl command.

**Run**:

~~~bash
install -m 0600 /path/to/examples/config/ss.json /etc/neca/ss.json
~~~

Then change paths, instances and exec to the following. Final configuration:

~~~json
{
  "schemaVersion": 1,
  "platform": "ss",
  "name": "strongSwan",
  "layout": "swanctl",
  "variables": {
    "swanctl": "/etc/swanctl",
    "pki": "/etc/swanctl/pki"
  },
  "paths": {
    "caConf": "/etc/neca/pki/ss/gen-1/openssl.cnf",
    "caCert": "/etc/neca/pki/ss/gen-1/ca.crt",
    "caKey": "/etc/neca/pki/ss/gen-1/ca.key",
    "indexFile": "/etc/neca/pki/ss/gen-1/index.txt",
    "serialFile": "/etc/neca/pki/ss/gen-1/serial",
    "crlNumFile": "/etc/neca/pki/ss/gen-1/crlnumber",
    "clientsDir": "/etc/neca/clients/ss",
    "crlFile": "/etc/neca/pki/ss/gen-1/crl.pem",
    "deployCrlDir": "/etc/neca/pki/ss/trust/crl",
    "trustBundleFile": "/etc/neca/pki/ss/trust/ca-bundle.pem",
    "trustCRLDir": "/etc/neca/pki/ss/trust/crl"
  },
  "instances": [
    {
      "id": "ikev2",
      "service": "strongswan",
      "reload": {
        "argv": ["swanctl", "--load-creds"],
        "host": true,
        "timeout": "30s"
      },
      "status": {
        "argv": ["swanctl", "--list-sas"],
        "host": true,
        "timeout": "10s"
      }
    }
  ],
  "profiles": {
    "client": {
      "days": 825,
      "keyBits": 2048,
      "san": ["client.example"],
      "eku": ["clientAuth"]
    },
    "server": {
      "days": 825,
      "keyBits": 4096,
      "san": ["vpn.example"],
      "eku": ["serverAuth"]
    }
  },
  "exec": {
    "prefix": [],
    "timeout": "60s",
    "actions": {
      "reload": {
        "argv": ["swanctl", "--load-creds"],
        "host": true,
        "timeout": "30s"
      },
      "connections": {
        "argv": ["swanctl", "--list-sas"],
        "host": true,
        "timeout": "15s"
      },
      "pools": {
        "argv": ["swanctl", "--list-pools"],
        "host": true,
        "timeout": "15s"
      }
    }
  }
}
~~~

**Purpose notes**:

- paths points at the CA you just created;
- clientsDir is where neca writes client certificates/private keys;
- trustBundleFile/trustCRLDir is where CA rotation deploys server trust;
- instances.reload uses swanctl --load-creds;
- exec.actions.connections/pools are used for runtime reads.

**If it fails**: if it reports missing paths, check caConf, caCert, caKey, indexFile, serialFile and crlNumFile; if it reports permissions, run chmod 600.

### 1.3 Adopt the CA and Check Status

**Purpose**: write the existing CA's metadata into the neca database; the private key is not copied.

**Run**:

~~~bash
neca ss ca adopt
neca ss ca status
~~~

**Expected**: the CA subject and the adopted time; if a CRL has been generated, the CRL path and next update time are shown as well.

**If it fails**: for ca.missing_file, check that the paths in ss.json point at real files.

### 1.4 Issue test1, test2, test3

**Purpose**: verify that the CA, the OpenSSL configuration and the client directory all work. Issue one user at a time.

**test1**:

~~~bash
neca ss issue test1 --profile client
~~~

**test2**:

~~~bash
neca ss issue test2 --profile client
~~~

**test3**:

~~~bash
neca ss issue test3 --profile client
~~~

**Expected**:

~~~text
ISSUED test1 1000
key  /etc/neca/clients/ss/test1.key
cert /etc/neca/clients/ss/test1.crt
~~~

Record each serial number separately. **If it fails**: if OpenSSL errors, check the CA's index.txt, serial, crlnumber and clientsDir permissions.

### 1.5 Verify the Certificates

**Purpose**: confirm the certificate can be verified by the CA and that the private key exists.

**Run**:

~~~bash
neca ss list
openssl x509 -in /etc/neca/clients/ss/test1.crt -noout -subject -issuer -dates
openssl verify -CAfile /etc/neca/pki/ss/gen-1/ca.crt /etc/neca/clients/ss/test1.crt
~~~

**Expected**:

~~~text
test1 active ...
subject=CN = test1
issuer=CN = neca ss test CA 1
/etc/neca/clients/ss/test1.crt: OK
~~~

### 1.6 Make strongSwan Load the Certificate and Connection

**Purpose**: confirm charon can read the certificates, private keys and connection configuration neca generated, not just that the files exist.

Put the CA bundle and the test1 certificate/private key into the swanctl directories:

~~~bash
install -d -m 0755 /etc/swanctl/conf.d /etc/swanctl/x509 /etc/swanctl/x509ca
install -d -m 0700 /etc/swanctl/private
install -m 0644 /etc/neca/pki/ss/gen-1/ca.crt /etc/swanctl/x509ca/neca-ca.crt
install -m 0644 /etc/neca/clients/ss/test1.crt /etc/swanctl/x509/test1.crt
install -m 0600 /etc/neca/clients/ss/test1.key /etc/swanctl/private/test1.key
~~~

Create a connection used only to verify loading:

~~~bash
cat > /etc/swanctl/conf.d/lab.conf <<EOF
connections {
  lab {
    version = 2
    local_addrs = %any
    remote_addrs = vpn.example
    proposals = aes256-sha256-modp2048
    local {
      auth = pubkey
      certs = test1.crt
      id = test1
    }
    remote {
      auth = pubkey
      id = remote.example
    }
  }
}
EOF
~~~

Load:

~~~bash
systemctl restart strongswan-starter
swanctl --load-all
swanctl --list-certs
swanctl --list-conns
~~~

**Expected**: loaded certificate, loaded RSA key, loaded connection lab; test1 and the CA are visible in the lists.

**If it fails**: if swanctl cannot reach charon, run systemctl status strongswan-starter first; if the certificate is not loaded, check the swanctl directories and file permissions. Plugin warnings usually mean optional plugins are not installed and do not affect certificate loading.

### 1.7 strongSwan CA Rotation

> Rotation is still experimental. v3.1.0 had a retire fingerprint gap; v3.1.1 fixes it, but retiring an old CA is still recommended only after you confirm old certificates have migrated.

**Purpose**: create a second-generation CA, distribute trust first, then switch default issuance.

Create the new CA:

~~~bash
neca ca create \
  --out /etc/neca/pki/ss/gen-2 \
  --cn "neca ss test CA 2" \
  --days 365 \
  --key-bits 2048 \
  --yes
~~~

Register it:

~~~bash
neca ss ca rotate prepare --new-dir /etc/neca/pki/ss/gen-2 --yes
neca ss ca rotate status
~~~

Generate the new generation CRL:

~~~bash
neca ss ca rotate crl --generation 2
~~~

Export and deploy trust:

~~~bash
neca ss ca rotate trust --out /etc/neca/pki/ss/trust-2
neca ss ca rotate deploy --yes
~~~

Activate:

~~~bash
neca ss ca rotate activate --generation 2 --yes
neca ss ca rotate status
~~~

**Expected**: gen1 is retiring, gen2 is active; deploy prints reloaded=true.

**Purpose**: confirm the new generation can issue; use test4 as the verification user so test1/test2/test3 are not overwritten.

~~~bash
neca ss issue test4 --profile client
openssl verify -CAfile /etc/neca/pki/ss/gen-2/ca.crt /etc/neca/clients/ss/test4.crt
~~~

**Do not run retire** until the retire fingerprint gap is fixed. The old generation may still have active credentials, yet retire can incorrectly succeed.

### 1.8 strongSwan Final Checklist

~~~bash
neca ss ca status
neca ss ca rotate status
neca ss list
~~~

Confirm: gen2 active; gen1 retiring; the certificate list is correct.

## 2. OpenVPN

### 2.1 Create the CA

**Purpose**: establish a separate CA for OpenVPN, not shared with strongSwan.

~~~bash
install -d -m 0700 /etc/neca/pki/op
install -d -m 0700 /etc/neca/pki/op/trust /etc/neca/pki/op/trust/crl
install -d -m 0700 /etc/neca/clients/op
neca ca create \
  --out /etc/neca/pki/op/gen-1 \
  --cn "neca op test CA 1" \
  --days 365 \
  --key-bits 2048 \
  --yes
~~~

### 2.2 Write op.json

**Purpose**: let neca find the OpenVPN CA, client directory, CRL, tls-crypt and reload command.

Final configuration:

~~~json
{
  "schemaVersion": 1,
  "platform": "op",
  "name": "OpenVPN",
  "layout": "easyrsa3",
  "variables": {
    "easyrsa": "/etc/neca/pki/op/gen-1",
    "clients": "/etc/neca/clients/op"
  },
  "paths": {
    "caConf": "/etc/neca/pki/op/gen-1/openssl.cnf",
    "caCert": "/etc/neca/pki/op/gen-1/ca.crt",
    "caKey": "/etc/neca/pki/op/gen-1/ca.key",
    "indexFile": "/etc/neca/pki/op/gen-1/index.txt",
    "serialFile": "/etc/neca/pki/op/gen-1/serial",
    "crlNumFile": "/etc/neca/pki/op/gen-1/crlnumber",
    "clientsDir": "/etc/neca/clients/op",
    "crlFile": "/etc/neca/pki/op/gen-1/crl.pem",
    "tlsCryptKey": "/etc/neca/pki/op/gen-1/tls-crypt.key",
    "deployCrlDir": "/etc/neca/pki/op/trust/crl",
    "trustBundleFile": "/etc/neca/pki/op/trust/ca-bundle.pem",
    "trustCRLDir": "/etc/neca/pki/op/trust/crl",
    "clientCABundleFile": "/etc/neca/clients/op/ca-bundle.pem"
  },
  "instances": [
    {
      "id": "tcp",
      "service": "openvpn-tcp",
      "proto": "tcp",
      "port": 443,
      "remote": "vpn.example",
      "dev": "tap",
      "reload": {
        "argv": ["systemctl", "restart", "openvpn"],
        "host": true,
        "timeout": "30s"
      }
    },
    {
      "id": "udp",
      "service": "openvpn-udp",
      "proto": "udp",
      "port": 1194,
      "remote": "vpn.example",
      "dev": "tap",
      "reload": {
        "argv": ["systemctl", "restart", "openvpn"],
        "host": true,
        "timeout": "30s"
      }
    }
  ],
  "profiles": {
    "client": {
      "days": 825,
      "keyBits": 2048,
      "san": ["client.example"],
      "eku": ["clientAuth"]
    }
  },
  "exec": {
    "prefix": [],
    "timeout": "60s",
    "actions": {
      "reload": {
        "argv": ["systemctl", "restart", "openvpn"],
        "host": true,
        "timeout": "30s"
      }
    }
  }
}
~~~

**Purpose notes**:

- tlsCryptKey is OpenVPN's Static key, not a random 32-byte value;
- clientCABundleFile is the CA bundle used when generating .ovpn files;
- instances' remote is used to generate the client .ovpn.

**If it fails**: if the tls-crypt file content is wrong, OpenVPN reports Insufficient key material; regenerate it as in 2.3.

### 2.3 Generate the tls-crypt Key and CA Bundle

**Purpose**: tls-crypt must be OpenVPN's own Static key; a random 32-byte file cannot be used.

**Run**:

~~~bash
openvpn --genkey secret /etc/neca/pki/op/gen-1/tls-crypt.key
chmod 600 /etc/neca/pki/op/gen-1/tls-crypt.key
~~~

**Expected**: the file header is OpenVPN Static key V1.

**If it fails**: if the file is only 32 bytes with no BEGIN header, OpenVPN fails to start with Insufficient key material.

Copy the initial CA bundle:

~~~bash
install -m 0644 /etc/neca/pki/op/gen-1/ca.crt /etc/neca/clients/op/ca-bundle.pem
~~~

> This page keeps the incorrect example only to explain the failure cause; in practice use only openvpn --genkey secret.

### 2.4 Adopt and Issue test1/test2/test3

~~~bash
neca op ca adopt
neca op ca status
~~~

Issue one by one:

~~~bash
neca op issue test1 --profile client
neca op issue test2 --profile client
neca op issue test3 --profile client
~~~

**Expected**: each user gets a cert, a key and two .ovpn files (tcp/udp).

Verify:

~~~bash
neca op list
openssl verify -CAfile /etc/neca/pki/op/gen-1/ca.crt /etc/neca/clients/op/test1.crt
~~~

### 2.5 Revoke, CRL, Renew

**Purpose**: confirm OpenVPN's certificate lifecycle and CRL updates.

Revoke test1:

~~~bash
neca op revoke test1 --reason superseded
neca op ca crl refresh
~~~

Renew test2:

~~~bash
neca op renew test2 --profile client
neca op list
~~~

**Expected**: test1 revoked; test2's original certificate revoked and its new name active; the CRL path updated.

### 2.6 Start the OpenVPN Server and Load Certificates

**Purpose**: verify that OpenVPN can load the CA, server certificate, private key, CRL and tls-crypt.

Generate the server certificate:

~~~bash
install -d -m 0700 /etc/openvpn/server
cp /etc/neca/pki/op/gen-1/openssl.cnf /tmp/op-server.cnf
printf '%s\n' \
  '[server_cert]' \
  'basicConstraints=CA:FALSE' \
  'keyUsage=digitalSignature,keyEncipherment' \
  'extendedKeyUsage=serverAuth' \
  'subjectAltName=@server_alt' \
  '[server_alt]' \
  'DNS.1=vpn.example' >> /tmp/op-server.cnf
~~~

Generate the key and CSR:

~~~bash
openssl req -new -newkey rsa:2048 -nodes \
  -keyout /etc/openvpn/server/lab.key \
  -out /etc/openvpn/server/lab.csr \
  -subj "/CN=openvpn-server"
~~~

Issue the server certificate:

~~~bash
openssl ca -config /tmp/op-server.cnf -batch -notext \
  -in /etc/openvpn/server/lab.csr \
  -out /etc/openvpn/server/lab.crt \
  -days 365 -extensions server_cert
chmod 600 /etc/openvpn/server/lab.key /etc/openvpn/server/lab.crt
openssl verify -CAfile /etc/neca/pki/op/gen-1/ca.crt /etc/openvpn/server/lab.crt
~~~

Write a minimal server configuration:

~~~bash
cat > /etc/openvpn/server/lab.conf <<EOF
port 1194
proto udp
dev tun
topology subnet
ca /etc/neca/pki/op/gen-1/ca.crt
cert /etc/openvpn/server/lab.crt
key /etc/openvpn/server/lab.key
crl-verify /etc/neca/pki/op/gen-1/crl.pem
tls-crypt /etc/neca/pki/op/gen-1/tls-crypt.key
dh none
server 10.8.0.0 255.255.255.0
ifconfig-pool-persist /var/lib/openvpn/ipp.txt
keepalive 10 60
persist-key
persist-tun
status /run/openvpn/server-lab.status 5
verb 3
EOF
chmod 600 /etc/openvpn/server/lab.conf
~~~

Start it:

~~~bash
install -d -m 0700 /var/lib/openvpn
systemctl reset-failed openvpn-server@lab
systemctl restart openvpn-server@lab
systemctl is-active openvpn-server@lab
~~~

**Expected**: active; the log shows loaded CRL, TUN/TAP device tun0 opened and Initialization Sequence Completed.

**If it fails**: if it reports a tls-crypt error, confirm you used openvpn --genkey secret; if TUN cannot be opened, check /dev/net/tun.

### 2.7 OpenVPN CA Rotation

**Purpose**: as with strongSwan, create a second-generation CA, distribute trust and activate the new generation.

~~~bash
neca ca create \
  --out /etc/neca/pki/op/gen-2 \
  --cn "neca op test CA 2" \
  --days 365 \
  --key-bits 2048 \
  --yes
neca op ca rotate prepare --new-dir /etc/neca/pki/op/gen-2 --yes
neca op ca rotate crl --generation 2
neca op ca rotate trust --out /etc/neca/pki/op/trust-2
neca op ca rotate deploy --yes
neca op ca rotate activate --generation 2 --yes
neca op ca rotate status
~~~

**Expected**: gen1 retiring, gen2 active.

Verify new-generation issuance:

~~~bash
neca op issue test4 --profile client
openssl verify -CAfile /etc/neca/pki/op/gen-2/ca.crt /etc/neca/clients/op/test4.crt
~~~

**Do not retire the old generation directly**, for the same reason as strongSwan.

### 2.8 OpenVPN Final Checklist

~~~bash
neca op ca status
neca op ca rotate status
neca op list
systemctl is-active openvpn-server@lab
ss -lunp | grep 1194
~~~

## 3. WireGuard

### 3.1 Create Directories and the Server Key

**Purpose**: WireGuard has no CA; it only needs a server key, interface configuration and client peers.

~~~bash
install -d -m 0700 /etc/wireguard /etc/wireguard/clients
umask 077
wg genkey > /etc/wireguard/server.key
wg pubkey < /etc/wireguard/server.key > /etc/wireguard/server.pub
chmod 600 /etc/wireguard/server.key
chmod 644 /etc/wireguard/server.pub
~~~

Create the server configuration:

~~~bash
cat > /etc/wireguard/wg0.conf <<EOF
[Interface]
PrivateKey = <server-private-key>
Address = 10.66.0.1/24
ListenPort = 51820
EOF
chmod 600 /etc/wireguard/wg0.conf
~~~

When running this for real, do not copy the private key by hand: fill in the contents of server.key, or use your own configuration-management method.

### 3.2 Create the WireGuard Reload Helper

**Purpose**: the wg-quick configuration contains wg-quick-only fields such as Address, and wg syncconf cannot parse the full wg0.conf directly. The helper first strips those fields with wg-quick strip, then runs syncconf.

**Run**:

~~~bash
cat > /usr/local/sbin/neca-wg-reload <<'EOF'
#!/bin/sh
set -eu
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
wg-quick strip wg0 > "$tmp"
wg syncconf wg0 "$tmp"
EOF
chmod 0755 /usr/local/sbin/neca-wg-reload
~~~

**Expected**: the command exits 0; wg show wg0 still shows the peers.

**If it fails**: if it reports that wg0 does not exist, run wg-quick up wg0 first; if strip fails, check whether wg0 is a wg-quick-managed configuration.

### 3.3 Write wg.json

**Purpose**: tell neca the server public key, client directory, address pool and endpoint.

Final configuration:

~~~json
{
  "schemaVersion": 1,
  "platform": "wg",
  "name": "WireGuard",
  "layout": "wg-quick",
  "variables": {
    "wg": "/etc/wireguard",
    "clients": "/etc/wireguard/clients"
  },
  "pool": "10.66.0.0/24",
  "endpoint": "vpn.example:51820",
  "dns": "1.1.1.1",
  "keepalive": 25,
  "allowedIPs": "10.66.0.0/24",
  "paths": {
    "configFile": "/etc/wireguard/wg0.conf",
    "serverPublicKey": "/etc/wireguard/server.pub",
    "clientsDir": "/etc/wireguard/clients"
  },
  "instances": [
    {
      "id": "wg0",
      "service": "wireguard",
      "reload": {
        "argv": ["/usr/local/sbin/neca-wg-reload"],
        "host": true,
        "timeout": "30s"
      }
    }
  ],
  "exec": {
    "prefix": [],
    "timeout": "60s",
    "actions": {
      "reload": {
        "argv": ["/usr/local/sbin/neca-wg-reload"],
        "host": true,
        "timeout": "30s"
      }
    }
  }
}
~~~

### 3.4 Issue test1/test2/test3

**Purpose**: generate peer configurations for three test users.

~~~bash
neca wg issue test1
neca wg issue test2
neca wg issue test3
neca wg list
~~~

**Expected**: three active, with conf files under /etc/wireguard/clients.

### 3.5 Start and Load Peers

**Purpose**: confirm that kernel WireGuard can load the configuration and peers, not just that the files were written.

~~~bash
modprobe wireguard
wg-quick up wg0
wg show
ip -brief addr show wg0
~~~

**Expected**: interface wg0, the listening port, peers such as test2/test3, and allowed IPs.

Revocation example:

~~~bash
neca wg revoke test1
neca wg list
wg show
~~~

**Do not** describe WireGuard as a CA rotation platform; it has no CA.

## 4. General CA Rotation Risks

### 4.1 The retire Fingerprint Gap That Existed in v3.1.0 (Fixed in v3.1.1)

Field testing found: for old credentials issued before a CA generation was registered, ca_fingerprint is empty. Even when the old generation still has active credentials, rotate retire can succeed.

This means:

- the old CA is marked retired, but the old certificates may still be valid;
- automatic retirement cannot serve as a security guarantee;
- before the fix, the recommendation was to stop at activate and consider retire only after a manual check.

A fix and regression tests were still needed afterward.

### 4.2 OpenVPN status Misses the CRL After Activation

After OpenVPN gen2 is activated, op ca status may not show the CRL even though the CRL file exists. When troubleshooting, do not rely on status alone: check crlFile and the CRL loading record in the OpenVPN log.

### 4.3 Client Distribution

neca does not push certificates/configuration to clients automatically:

- strongSwan client configuration is managed by the deployer;
- OpenVPN only generates .ovpn files;
- WireGuard only generates peer configurations;
- trust distribution and client updates must be done by hand.

## 5. Backup, Verification and Rollback

### 5.1 CA Backup

~~~bash
neca ss ca backup --dir /var/backups/neca
find /var/backups/neca -maxdepth 2 -type f -printf '%m %p\n' | sort
~~~

**Expected**: 0600 files containing ca.crt, ca.key, openssl.cnf, index, serial, crlnumber and manifest.json.

### 5.2 Full Backup

~~~bash
neca backup create --out /var/backups/neca/neca-lab-full.tar.gz
neca backup verify --file /var/backups/neca/neca-lab-full.tar.gz
~~~

**Expected**: BACKUP and VERIFY, exit code 0.

### 5.3 Before an Upgrade

1. take a full backup first;
2. replace the binary;
3. run only read-only list/status checks first;
4. do not overwrite the configuration of a running platform directly;
5. roll back using the backup; do not downgrade SQLite directly.

## 6. Common Failure Checklist

| Symptom | Check |
|---|---|
| config.insecure_permissions | chmod 600 the configuration file |
| config.invalid_json | check the syntax with python3 -m json.tool |
| ca.missing_file | check paths in ss.json/op.json |
| OpenSSL reports index/serial errors | check the CA directory permissions and files |
| OpenVPN tls-crypt error | regenerate with openvpn --genkey secret |
| strongSwan certificate not loaded | check the /etc/swanctl directories, file permissions and charon status |
| WireGuard interface not started | check /dev/net/tun, the kernel module and wg0.conf |
| old certificates still usable after retire | known fingerprint gap in the current version; do not rely on retire for now |

## 7. Verification Scope of This Page

- completed on a Debian 12 test VM with the neca v3.1.1 Release;
- strongSwan/OpenVPN/WireGuard were all started and loaded their configuration/certificates;
- no real IKE, OpenVPN client or WireGuard handshake was performed;
- test1/test2/test3 in the examples are test users; use your own naming convention in production.
