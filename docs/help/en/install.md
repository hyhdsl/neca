# 📦 Install, upgrade and rollback

> This page contains exactly two installation paths: **Docker Compose (Method A)** and **Linux binary (Method B)**.
> Choose one path; do not mix them. The A1–A6 / B1–B4 markers show where each path starts and ends;
> upgrade, rollback and uninstall are shared post-install procedures (C1–C3).

## 0. Overall process boundaries

| Path | Starts at | Ends at | Requires |
|---|---|---|---|
| Method A: Docker Compose | **A1 Prepare directories and files** | **A6 Verify the Docker installation** | Docker, Compose and the deploy files in the repository |
| Method B: Linux binary | **B1 Download and verify** | **B4 Check configuration/PKI prerequisites** | Linux amd64/arm64, OpenSSL; CLI only |
| Shared procedure | **C1 Upgrade** | **C3 Uninstall** | A completed A or B |

**Page start:** read this section first and choose A or B.

**Page end:** complete A6 or B4.
**Do not mix paths:** the Docker path runs from A1 to A6; the binary path runs from B1 to B4. The binary path does not include Web/helper.

## 0.1 Runtime resource baseline

The values below were measured on 2026-11-28 on Linux amd64 with 2 vCPU and 1.6 GiB RAM under low load, plus a safety margin; CLI and Web are listed separately, and host Docker, strongSwan, reverse-proxy or high-concurrency/large-PKI overhead is not included.

| Component | Minimum (low-load headroom) | Recommended |
|---|---|---|
| `neca` CLI | 1 vCPU / 64 MiB RAM / 256 MiB free disk | 1 vCPU / 256 MiB / 1 GiB |
| `neca-web` + helper | 1 vCPU / 256 MiB / 512 MiB free disk | 2 vCPU / 512 MiB / 2 GiB |

Observed reference: under a 16 MiB container limit the CLI could run `version` and stayed at about 2.8 MiB RSS; Web/helper together stayed at about 15.5 MiB RSS and the healthcheck reported healthy; the two images were about 126.5 MiB and 135.7 MiB. Docker, OpenSSL and browser prerequisites follow the installation steps on this page; host details that are not listed separately are considered acceptable once the installation verification passes and they work normally.

After downloading the release assets, complete the public-key fingerprint check, checksums verification and Git tag verification described in [GPG verification](gpg.md) before running any installation command.

## Method A: Docker Compose installation (A1–A6)

**Path scope:** A1–A6; A5 is the optional Web write capability. Completing A6 completes the Docker installation.

### A1. Prepare directories and files

From the repository root (or wherever the deploy files are available):

~~~bash
install -d -m 0755 /opt/ipsec
install -m 0600 deploy/neca.env.example /opt/ipsec/neca.env
install -m 0644 deploy/docker-compose.neca.yml /opt/ipsec/docker-compose.neca.yml
install -m 0755 deploy/init-web-secrets.sh /opt/ipsec/init-web-secrets.sh
install -d -m 0750 -o root -g neca-web /opt/ipsec/config
install -m 0600 deploy/neca.json.example /opt/ipsec/config/neca.json
~~~

`neca.env` keeps only the bootstrap entry:

~~~bash
NECA_CONFIG=/opt/ipsec/config/neca.json
~~~

Write the real `SERVER_ID`, `ORG` and `CA_CN` into `/opt/ipsec/config/neca.json`; never commit them to the repository.
The configuration directory is mounted separately into the Web container so that SIGHUP can see the newly and atomically replaced file.

### A2. Install the command wrapper

~~~bash
install -m 0755 deploy/neca-wrapper.sh /usr/local/bin/neca
neca version
neca config validate
~~~

In non-interactive environments the wrapper automatically uses `docker compose run -T` and passes `NECA_LANG` into the container.

### A3. Start lite

~~~bash
cd /opt/ipsec
docker compose -f docker-compose.neca.yml run --rm neca cert list
~~~

Or pull the pinned version image first:

~~~bash
docker pull ghcr.io/hyhdsl/neca:v2.2.0
~~~

### A4. Optional: start the read-only Web panel

~~~bash
cd /opt/ipsec
NECA_IMAGE=ghcr.io/hyhdsl/neca:v2.2.0 ./init-web-secrets.sh
docker compose -f docker-compose.neca.yml --profile web up -d web
~~~

The script interactively prompts for the administrator password (no echo, not written to shell history) and creates
`/opt/ipsec/web-secrets/`. Save the password to a password manager immediately; if the deployment process generated an
initial password file elsewhere, delete it after the first login. To reset the password, regenerate `password.hash`.

If `/opt/ipsec/pki/ca` already exists, the script also sets group inheritance and fixes `index.txt` to
`root:neca-web 0640`, so the Web panel does not report permission denied when reading the index.

By default the panel only listens on `127.0.0.1:18080`, and the application is not allowed to listen on `0.0.0.0` directly. Restart `neca-web` after changing `web.listen`. The recommended path is to connect to the VPN first and then access the panel through a stable domain inside the VPN; public-internet or ordinary internal-network access requires the deployer to terminate TLS on the same host with a reverse proxy in front of the loopback port, and the deployer owns TLS, access control, rate limiting and auditing.

### A4.1 Install the host reload broker (from v2.1.0; required for write capability)

Since v2.1.0 the helper no longer accesses the Docker socket directly; certificate reloads run through the fixed
`load-creds` interface of the host `neca-reloadd`. Install it as root from the release-assets directory:

~~~bash
sudo ./install-neca-reloadd.sh --container <VPN container name> \
  --binary ./neca-reloadd-linux-amd64 --start
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
stat -c '%a %U:%G' /run/neca/reload.sock
~~~

The expected socket is `600 root root`. The broker only runs the fixed `load-creds` action; do not extend it to arbitrary
Docker commands. Do not enable the Web write capability until the broker is installed.

### A5. Optional: enable the Web write capability

~~~bash
cd /opt/ipsec
docker compose -f docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
neca web status
neca web readonly off
~~~

The write capability is not the default. `readonly off` requires a healthy helper, correct socket permissions and an existing CA private key.
See [Web panel](web.md) and [Security, permissions and backups](security.md) for details.

### A6. Verify the Docker installation (end of Method A)

After A6 the Docker installation path is complete:

~~~bash
neca version
neca config validate
neca web status
neca doctor
~~~

If the optional Web panel is running, open it through a stable domain inside the VPN or with OpenSSH local forwarding, and confirm the login page, certificate list and download entry points.

## Method B: Linux binary installation (B1–B4)

**Path scope:** B1–B4. Installs the lite CLI only, without Web/helper; complete certificate operations still need configuration, PKI and OpenSSL.

### B1. Download and verify the binary

~~~bash
VERSION=v2.2.0
curl -fLO "https://github.com/hyhdsl/neca/releases/download/${VERSION}/neca-linux-amd64"
curl -fLO "https://github.com/hyhdsl/neca/releases/download/${VERSION}/checksums.txt"
grep " neca-linux-amd64$" checksums.txt > /tmp/neca-checksum
sha256sum -c /tmp/neca-checksum
~~~

On arm64 hosts replace `neca-linux-amd64` with `neca-linux-arm64`.
This path has been verified in a Debian bookworm container for download, verification, installation, `--version` and `help`;
the Docker deployment has not yet been replaced directly on a production host.

### B2. Install to the system path

~~~bash
sudo install -m 0755 neca-linux-amd64 /usr/local/bin/neca
~~~

Confirm that `openssl` is available. The binary path does not provide the Web panel; return to Method A when you need Web/helper.

### B3. Verify the binary installation

~~~bash
neca --version
neca help
neca --lang en-US help
~~~

### B4. Check configuration and PKI prerequisites (end of Method B)

The binary only provides the CLI itself; before issuing or revoking, prepare the configuration,
PKI directory and `openssl` as described in [Security, permissions and backups](security.md). You can run the following first:

~~~bash
neca config validate
neca doctor
~~~

After B4 the binary installation path is complete.

## Shared procedures: upgrade, rollback and uninstall (C1–C3)

**Path scope:** C1–C3; starts with upgrade and ends with uninstall. These procedures apply to a completed A or B.

### C1. Upgrade

Back up before upgrading:

~~~bash
neca backup create --gpg-recipient <recipient fingerprint> \
  --out /root/neca-backup-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
neca backup verify --archive /root/neca-backup-<timestamp>.tar.gz.gpg
~~~

The command requires root; by default it includes `config`, `pki`, `clients`, `downloads`, `swanctl`, `web-secrets` and more, and it writes a `.sha256` sidecar after success. Verification requires the private key; see
[Deployment and daily operations](operations.md#backups) for restore and further details.

Docker path: install or update the broker as described in A4.1 first, then update the image tag in the compose file and run:

~~~bash
docker pull ghcr.io/hyhdsl/neca:v2.2.0
docker pull ghcr.io/hyhdsl/neca-web:v2.2.0
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web up -d web
~~~

When the write capability is enabled, recreate the helper as well:

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
~~~

On startup the new helper renames the old `web-audit.log` to legacy and creates a root-only
`web-audit/` directory; do not mount the audit directory into the Web container.

Binary path: rerun B1–B3 and replace `/usr/local/bin/neca`.
After changing `readOnly` / `idleTimeout`, send SIGHUP:

~~~bash
docker kill --signal=HUP neca-web
~~~

Running `up -d` alone does not make the running Web process re-read the configuration; listener settings such as `web.listen` still require a restart.

### C2. Rollback

1. Stop Web/helper;
2. Restore the backed-up `pki`, `clients`, `swanctl`, `neca.json` and `web-secrets`;
3. Switch the compose image tag back to the previous version, or restore the old binary;
4. Restart the corresponding containers or run `neca --version` to verify.

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web stop web web-helper
~~~

lite and neca-web must use the same version; do not mix an old CLI with a new Web panel.

### C3. Uninstall (end of the shared procedures)

Stopping and removing the containers does not delete the data under `/opt/ipsec`. Once you are sure the Web panel is no longer needed:

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write down
~~~

For a binary installation you can remove `/usr/local/bin/neca` manually; do not run commands that delete the data directory, and back up before uninstalling.

## Further reading

- This installation page is authoritative for deployment, upgrade and rollback; internal design documents are kept locally by the maintainers and are not published.
- [Security, permissions and backups](security.md)
