# 从零部署（按平台）

> 本文面向第一次部署 neca 的管理员。命令按“一步一个小段”组织，每一步都说明目的、应看到的结果和失败检查点。
>
> 本文的流程已在 Debian 12 + neca v3.1.1 Release 上验证；示例使用 test1、test2、test3。示例路径和域名是占位符，必须替换成自己的环境。

## 阅读方式

- 先完成第 0 章通用准备。
- 只选择实际使用的平台：strongSwan、OpenVPN 或 WireGuard。
- 每个平台先看完整流程，再逐条执行命令；不要一次复制整页。
- 最终配置 JSON 在每个平台章节末尾，可直接对照修改。
- CA 轮换仍为 experimental；v3.1.0 曾存在 retire 指纹缺口；v3.1.1 已修复，但仍建议只在确认旧证书已迁移后退役旧 CA。

## 0. 通用准备

### 0.1 确认系统和权限

**目的**：确认是受支持的 Linux 环境，并知道后续命令是否需要 root。

**执行**：

~~~bash
id
cat /etc/os-release
uname -a
~~~

**应看到**：

- Linux；
- 当前用户是 root，或你有可用的 sudo；
- 磁盘至少有几 GB 可用空间。

**失败检查**：如果不是 Linux，neca v3.1 不适用；如果磁盘不足，先清理或扩容。

### 0.2 创建基础目录

**目的**：先把配置、CA、客户端和备份目录区分开，避免权限混在一起。

**执行**：

~~~bash
install -d -m 0700 /etc/neca
install -d -m 0700 /etc/neca/clients
install -d -m 0700 /etc/neca/pki
install -d -m 0700 /var/lib/neca
install -d -m 0700 /var/log/neca
install -d -m 0700 /var/backups/neca
~~~

**应看到**：目录创建成功，权限为 700。

**失败检查**：普通用户无权限创建时使用 sudo；不要把配置目录改成所有人可读。

### 0.3 安装 neca 依赖

**目的**：安装 OpenSSL 和平台工具。neca 的 SQLite 已编译进二进制，不需要安装 SQLite 服务。

按实际平台选择命令，不要全部执行。

**strongSwan**：

~~~bash
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y strongswan strongswan-swanctl openssl ca-certificates
~~~

**OpenVPN**：

~~~bash
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y openvpn openssl ca-certificates
~~~

**WireGuard**：

~~~bash
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y wireguard-tools openssl ca-certificates
~~~

**可选检查工具**：

~~~bash
apt-get install -y sqlite3
~~~

sqlite3 只用于手工检查数据库，不是 neca 运行依赖。

**应看到**：命令退出码为 0，openssl 可用。

**失败检查**：确认发行版软件源可访问；RHEL 系发行版把 apt-get 换成 dnf。

### 0.4 安装 neca Release

**目的**：使用经过校验的 Release 二进制，而不是从不明来源复制可执行文件。

**执行**：

~~~bash
cd /root
curl -fLO https://github.com/hyhdsl/neca/releases/download/v3.1.1/neca-linux-amd64
curl -fLO https://github.com/hyhdsl/neca/releases/download/v3.1.1/checksums.txt
curl -fLO https://github.com/hyhdsl/neca/releases/download/v3.1.1/checksums.txt.asc
curl -fLO https://github.com/hyhdsl/neca/releases/download/v3.1.1/neca-gpg-key.asc
~~~

**目的**：校验文件。checksums 校验下载是否完整，GPG 校验 checksums 是否由 neca 发布密钥签名。

~~~bash
sha256sum -c checksums.txt
gpg --batch --import neca-gpg-key.asc
gpg --verify checksums.txt.asc checksums.txt
~~~

**应看到**：

~~~text
neca-linux-amd64: OK
gpg: Good signature
~~~

**失败检查**：如果 sha256 不匹配，重新下载；如果 GPG 失败，不要安装，检查是否下载了错误的 checksums/签名。

安装并确认版本：

~~~bash
install -m 0755 neca-linux-amd64 /usr/local/bin/neca
neca --version
~~~

**应看到**：

~~~text
neca v3.1.1 ... linux/amd64
~~~

### 0.5 写全局配置 neca.json

**目的**：告诉 neca 元数据数据库、审计和备份放在哪里。

先创建：

~~~bash
install -m 0600 /path/to/examples/config/neca.json /etc/neca/neca.json
chmod 600 /etc/neca/neca.json
chown root:root /etc/neca/neca.json
~~~

最终配置：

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

字段目的：

- schemaVersion：配置格式版本，当前为 1；
- storePath：SQLite 元数据文件；
- audit.file：JSONL 审计文件；
- audit.maxBytes/keep/maxAgeDays/maxTotalBytes：审计轮转和保留；
- backup.dir：默认备份目录；
- language：zh-CN、zh-TW 或 en-US。

**失败检查**：如果提示 config.insecure_permissions，执行 chmod 600；如果提示 config.invalid_json，用 python3 -m json.tool 检查语法。

## 1. strongSwan

### 1.1 创建 CA

**目的**：先生成一套测试 CA，后续客户端证书都由它签发。

**执行**：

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

**应看到**：打印 CA subject、指纹（示例中省略）、到期时间和 DIR。

**失败检查**：输出目录非空会拒绝；先确认路径没有旧文件。

### 1.2 写 ss.json

**目的**：告诉 neca 去哪里找 CA、客户端目录、CRL 和 swanctl 命令。

**执行**：

~~~bash
install -m 0600 /path/to/examples/config/ss.json /etc/neca/ss.json
~~~

然后把 paths、instances、exec 修改为下面内容。最终配置：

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

**目的说明**：

- paths 指向你刚刚创建的 CA；
- clientsDir 是 neca 输出客户端证书/私钥的地方；
- trustBundleFile/trustCRLDir 是 CA 轮换部署服务端信任的位置；
- instances.reload 使用 swanctl --load-creds；
- exec.actions.connections/pools 供运行态读取。

**失败检查**：如果提示 paths 缺失，检查 caConf、caCert、caKey、indexFile、serialFile、crlNumFile；如果提示权限，执行 chmod 600。

### 1.3 采用 CA 并查看状态

**目的**：把已有 CA 的元数据写入 neca 数据库；不复制私钥。

**执行**：

~~~bash
neca ss ca adopt
neca ss ca status
~~~

**应看到**：CA subject、adopted 时间；如果 CRL 已生成，还会显示 CRL 路径和下次更新时间。

**失败检查**：如果 ca.missing_file，检查 ss.json 的 paths 是否指向真实文件。

### 1.4 签发 test1、test2、test3

**目的**：验证 CA、OpenSSL 配置和客户端目录都能工作。一次只执行一个用户。

**test1**：

~~~bash
neca ss issue test1 --profile client
~~~

**test2**：

~~~bash
neca ss issue test2 --profile client
~~~

**test3**：

~~~bash
neca ss issue test3 --profile client
~~~

**应看到**：

~~~text
ISSUED test1 1000
key  /etc/neca/clients/ss/test1.key
cert /etc/neca/clients/ss/test1.crt
~~~

分别记录序列号。**失败检查**：如果 OpenSSL 报错，检查 CA 的 index.txt、serial、crlnumber 和 clientsDir 权限。

### 1.5 验证证书

**目的**：确认证书能被 CA 验证，且私钥存在。

**执行**：

~~~bash
neca ss list
openssl x509 -in /etc/neca/clients/ss/test1.crt -noout -subject -issuer -dates
openssl verify -CAfile /etc/neca/pki/ss/gen-1/ca.crt /etc/neca/clients/ss/test1.crt
~~~

**应看到**：

~~~text
test1 active ...
subject=CN = test1
issuer=CN = neca ss test CA 1
/etc/neca/clients/ss/test1.crt: OK
~~~

### 1.6 让 strongSwan 加载证书和连接

**目的**：确认 charon 能读取 neca 生成的证书、私钥和连接配置，而不只是文件存在。

把 CA bundle、test1 证书/私钥放入 swanctl 目录：

~~~bash
install -d -m 0755 /etc/swanctl/conf.d /etc/swanctl/x509 /etc/swanctl/x509ca
install -d -m 0700 /etc/swanctl/private
install -m 0644 /etc/neca/pki/ss/gen-1/ca.crt /etc/swanctl/x509ca/neca-ca.crt
install -m 0644 /etc/neca/clients/ss/test1.crt /etc/swanctl/x509/test1.crt
install -m 0600 /etc/neca/clients/ss/test1.key /etc/swanctl/private/test1.key
~~~

创建仅用于加载验证的连接：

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

加载：

~~~bash
systemctl restart strongswan-starter
swanctl --load-all
swanctl --list-certs
swanctl --list-conns
~~~

**应看到**：loaded certificate、loaded RSA key、loaded connection lab；列表里能看到 test1 和 CA。

**失败检查**：如果 swanctl 连不上 charon，先 systemctl status strongswan-starter；如果证书没加载，检查 swanctl 目录和文件权限。插件告警通常是可选插件未安装，不影响证书加载。

### 1.7 strongSwan CA 轮换

> 轮换仍为 experimental。v3.1.0 曾有 retire 指纹缺口；v3.1.1 已修复，但仍建议只在确认旧证书已迁移后退役旧 CA。

**目的**：创建第二代 CA，先分发信任，再切换默认签发。

创建新 CA：

~~~bash
neca ca create \
  --out /etc/neca/pki/ss/gen-2 \
  --cn "neca ss test CA 2" \
  --days 365 \
  --key-bits 2048 \
  --yes
~~~

登记：

~~~bash
neca ss ca rotate prepare --new-dir /etc/neca/pki/ss/gen-2 --yes
neca ss ca rotate status
~~~

生成新代 CRL：

~~~bash
neca ss ca rotate crl --generation 2
~~~

导出并部署信任：

~~~bash
neca ss ca rotate trust --out /etc/neca/pki/ss/trust-2
neca ss ca rotate deploy --yes
~~~

激活：

~~~bash
neca ss ca rotate activate --generation 2 --yes
neca ss ca rotate status
~~~

**应看到**：gen1 为 retiring，gen2 为 active；deploy 打印 reloaded=true。

**目的**：确认新代能签发；使用 test4 作为验证用户，不覆盖 test1/test2/test3。

~~~bash
neca ss issue test4 --profile client
openssl verify -CAfile /etc/neca/pki/ss/gen-2/ca.crt /etc/neca/clients/ss/test4.crt
~~~

**不要执行 retire**，直到 retire 指纹缺口修复。当前旧代仍可能有 active 凭据，但 retire 可能错误成功。

### 1.8 strongSwan 最终检查清单

~~~bash
neca ss ca status
neca ss ca rotate status
neca ss list
~~~

应确认：active gen2；gen1 retiring；证书列表正确。

## 2. OpenVPN

### 2.1 创建 CA

**目的**：为 OpenVPN 建立独立 CA，不与 strongSwan 混用。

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

### 2.2 写 op.json

**目的**：让 neca 找到 OpenVPN CA、客户端目录、CRL、tls-crypt 和 reload 命令。

最终配置：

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

**目的说明**：

- tlsCryptKey 是 OpenVPN 的 Static key，不是随机 32 字节；
- clientCABundleFile 是生成 .ovpn 时使用的 CA bundle；
- instances 的 remote 用于生成客户端 .ovpn。

**失败检查**：如果 tls-crypt 文件内容不对，OpenVPN 会报 Insufficient key material；按 2.3 重新生成。

### 2.3 生成 tls-crypt key 和 CA bundle

**目的**：tls-crypt 必须是 OpenVPN 自己的 Static key；不能用随机 32 字节文件。

**执行**：

~~~bash
openvpn --genkey secret /etc/neca/pki/op/gen-1/tls-crypt.key
chmod 600 /etc/neca/pki/op/gen-1/tls-crypt.key
~~~

**应看到**：文件头为 OpenVPN Static key V1。

**失败检查**：如果文件只有 32 字节、没有 BEGIN 头，OpenVPN 启动会报 Insufficient key material。

复制初始 CA bundle：

~~~bash
install -m 0644 /etc/neca/pki/op/gen-1/ca.crt /etc/neca/clients/op/ca-bundle.pem
~~~

> 本文保留错误示例是为了说明失败原因；实际执行只使用 openvpn --genkey secret。

### 2.4 采用并签发 test1/test2/test3

~~~bash
neca op ca adopt
neca op ca status
~~~

逐个签发：

~~~bash
neca op issue test1 --profile client
neca op issue test2 --profile client
neca op issue test3 --profile client
~~~

**应看到**：每个用户生成 cert、key 和 tcp/udp 两份 .ovpn。

验证：

~~~bash
neca op list
openssl verify -CAfile /etc/neca/pki/op/gen-1/ca.crt /etc/neca/clients/op/test1.crt
~~~

### 2.5 吊销、CRL、续期

**目的**：确认 OpenVPN 的证书生命周期和 CRL 更新。

吊销 test1：

~~~bash
neca op revoke test1 --reason superseded
neca op ca crl refresh
~~~

续期 test2：

~~~bash
neca op renew test2 --profile client
neca op list
~~~

**应看到**：test1 revoked；test2 原证书 revoked，新名字 active；CRL 路径更新。

### 2.6 OpenVPN 服务端启动和证书加载

**目的**：验证 OpenVPN 能加载 CA、服务端证书、私钥、CRL 和 tls-crypt。

生成服务端证书：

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

生成密钥和 CSR：

~~~bash
openssl req -new -newkey rsa:2048 -nodes \
  -keyout /etc/openvpn/server/lab.key \
  -out /etc/openvpn/server/lab.csr \
  -subj "/CN=openvpn-server"
~~~

签发服务端证书：

~~~bash
openssl ca -config /tmp/op-server.cnf -batch -notext \
  -in /etc/openvpn/server/lab.csr \
  -out /etc/openvpn/server/lab.crt \
  -days 365 -extensions server_cert
chmod 600 /etc/openvpn/server/lab.key /etc/openvpn/server/lab.crt
openssl verify -CAfile /etc/neca/pki/op/gen-1/ca.crt /etc/openvpn/server/lab.crt
~~~

写最小服务端配置：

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

启动：

~~~bash
install -d -m 0700 /var/lib/openvpn
systemctl reset-failed openvpn-server@lab
systemctl restart openvpn-server@lab
systemctl is-active openvpn-server@lab
~~~

**应看到**：active；日志出现 loaded CRL、TUN/TAP device tun0 opened、Initialization Sequence Completed。

**失败检查**：如果提示 tls-crypt 错误，确认已用 openvpn --genkey secret；如果 TUN 打不开，检查 /dev/net/tun。

### 2.7 OpenVPN CA 轮换

**目的**：与 strongSwan 一样，创建第二代 CA、分发信任、激活新代。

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

**应看到**：gen1 retiring，gen2 active。

验证新代签发：

~~~bash
neca op issue test4 --profile client
openssl verify -CAfile /etc/neca/pki/op/gen-2/ca.crt /etc/neca/clients/op/test4.crt
~~~

**不要直接 retire 旧代**，原因同 strongSwan。

### 2.8 OpenVPN 最终检查清单

~~~bash
neca op ca status
neca op ca rotate status
neca op list
systemctl is-active openvpn-server@lab
ss -lunp | grep 1194
~~~

## 3. WireGuard

### 3.1 创建目录和服务端密钥

**目的**：WireGuard 没有 CA；只需要服务器 key、接口配置和客户端 peer。

~~~bash
install -d -m 0700 /etc/wireguard /etc/wireguard/clients
umask 077
wg genkey > /etc/wireguard/server.key
wg pubkey < /etc/wireguard/server.key > /etc/wireguard/server.pub
chmod 600 /etc/wireguard/server.key
chmod 644 /etc/wireguard/server.pub
~~~

创建服务器配置：

~~~bash
cat > /etc/wireguard/wg0.conf <<EOF
[Interface]
PrivateKey = <server-private-key>
Address = 10.66.0.1/24
ListenPort = 51820
EOF
chmod 600 /etc/wireguard/wg0.conf
~~~

实际执行时不要手抄私钥：把 server.key 的内容填入，或使用你自己的配置管理方式。

### 3.2 创建 WireGuard 重载 helper

**目的**：wg-quick 的配置包含 Address 等 wg-quick 专用字段，wg syncconf 不能直接解析完整 wg0.conf。helper 会先用 wg-quick strip 去掉这些字段，再执行 syncconf。

**执行**：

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

**应看到**：命令退出码 0；wg show wg0 仍能看到 peer。

**失败检查**：如果提示 wg0 不存在，先执行 wg-quick up wg0；如果 strip 失败，检查 wg0 是否是 wg-quick 管理的配置。

### 3.3 写 wg.json

**目的**：告诉 neca 服务器公钥、客户端目录、地址池和端点。

最终配置：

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

### 3.4 签发 test1/test2/test3

**目的**：为三个测试用户生成 peer 配置。

~~~bash
neca wg issue test1
neca wg issue test2
neca wg issue test3
neca wg list
~~~

**应看到**：三个 active，conf 文件在 /etc/wireguard/clients。

### 3.5 启动并加载 peer

**目的**：确认内核 WireGuard 能加载配置和 peer，而不是只写文件。

~~~bash
modprobe wireguard
wg-quick up wg0
wg show
ip -brief addr show wg0
~~~

**应看到**：interface wg0、监听端口、test2/test3 等 peer 和 allowed IPs。

吊销示例：

~~~bash
neca wg revoke test1
neca wg list
wg show
~~~

**不要**把 WireGuard 说成 CA 轮换平台；它没有 CA。

## 4. CA 轮换的通用风险

### 4.1 v3.1.0 曾存在的 retire 指纹缺口（v3.1.1 已修复）

实测发现：在 CA 代登记前签发的旧凭据，ca_fingerprint 为空。即使旧代仍有 active 凭据，rotate retire 也可能成功。

这意味着：

- 旧 CA 被标记 retired，但旧证书仍可能有效；
- 自动退役不能作为安全保证；
- 修复前，建议只做到 activate，人工确认后再考虑 retire。

后续需要修复并补回归测试。

### 4.2 OpenVPN 激活后 status 缺少 CRL

OpenVPN gen2 激活后，op ca status 可能不显示 CRL，虽然 CRL 文件存在。排障时不要只看 status，检查 crlFile 和 OpenVPN 日志中的 CRL 加载记录。

### 4.3 客户端分发

neca 不自动把证书/配置推送到客户端：

- strongSwan 客户端配置由部署方管理；
- OpenVPN 只生成 .ovpn；
- WireGuard 只生成 peer 配置；
- 信任分发和客户端更新需要人工完成。

## 5. 备份、验证与回滚

### 5.1 CA 备份

~~~bash
neca ss ca backup --dir /var/backups/neca
find /var/backups/neca -maxdepth 2 -type f -printf '%m %p\n' | sort
~~~

**应看到**：0600 文件，包含 ca.crt、ca.key、openssl.cnf、index、serial、crlnumber、manifest.json。

### 5.2 完整备份

~~~bash
neca backup create --out /var/backups/neca/neca-lab-full.tar.gz
neca backup verify --file /var/backups/neca/neca-lab-full.tar.gz
~~~

**应看到**：BACKUP 和 VERIFY，退出码 0。

### 5.3 升级前

1. 先做完整备份；
2. 替换二进制；
3. 先运行 list/status 只读验证；
4. 不要直接覆盖运行中的平台配置；
5. 回滚使用备份，不要直接降级 SQLite。

## 6. 常见失败检查表

| 现象 | 检查 |
|---|---|
| config.insecure_permissions | chmod 600 配置文件 |
| config.invalid_json | python3 -m json.tool 检查语法 |
| ca.missing_file | 检查 ss.json/op.json 的 paths |
| OpenSSL 报 index/serial 错误 | 检查 CA 目录权限和文件 |
| OpenVPN tls-crypt 错误 | 用 openvpn --genkey secret 重新生成 |
| strongSwan 证书未加载 | 检查 /etc/swanctl 目录、文件权限、charon 状态 |
| WireGuard 接口未启动 | 检查 /dev/net/tun、内核模块、wg0.conf |
| retire 后有旧证书仍可用 | 当前版本的已知指纹缺口，暂不要依赖 retire |

## 7. 本文验证范围

- 已在 Debian 12 测试 VM 使用 neca v3.1.1 Release 完成；
- strongSwan/OpenVPN/WireGuard 均已启动并加载配置/证书；
- 未进行真实 IKE、OpenVPN 客户端和 WireGuard 握手；
- 示例中的 test1/test2/test3 是测试用户，生产请使用自己的命名规范。
