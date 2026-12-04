# Security Policy

**Language / 语言：** [简体中文](SECURITY.md) · English (current) · [繁體中文](SECURITY_zh-TW.md)

## v2 is end-of-life (EOL)

v2.x (including v2.2.1 and v2.3.0) is end-of-life and receives no security fixes. The repository is being rewritten as v3; no stable v3 release exists yet, so there is currently no supported stable version. Security reports can still use the existing channel, but no fix is promised.

## Supported versions

- v2.x (including v2.2.1 and v2.3.0) is end-of-life and receives no security fixes.
- v3 is under development; no stable supported version exists before v3.0.0.
- Earlier versions are unsupported; back up the PKI, config and certificate material before upgrading.

## Deployment boundary

- The Web panel listens on loopback only by default; access from inside the VPN is recommended. Public or ordinary internal-network exposure must be fronted by a TLS reverse proxy on the same host, with TLS, access control, rate limiting and audit retention owned by the deployer.
- The application provides no built-in TLS and must not be changed to a public listener; trusted-proxy mode requires secure cookies.

## Web/helper/broker maintenance boundary

- The Web panel, Web root helper and broker (necap) are feature-frozen and maintenance-paused: no new features, no routine maintenance, and they are not a TUI/core release gate.
- Known limitations and issues are recorded in the Web panel section of the README and in this policy. Security reports still follow the private process below; the project does not promise a fix timeline or SLA, and fixes are assessed by current support scope and impact.

## Public-exposure testing gap

- This version has not been tested in a public or ordinary internal-network exposure. Resource and staffing constraints prevented penetration testing, WAF/rate-limit validation and long-running audit verification in a real exposed environment.
- Public exposure is supported but not recommended. Deployers must complete their own TLS, reverse proxy, access control, rate limiting, audit retention and security testing; if that cannot be done, keep access inside the VPN.
- This gap is not closed by the v2.0.0 release. If public validation is completed later, it will be recorded in the release notes and in this policy.

## Reporting a vulnerability

- Do not disclose exploitable details through public issues, discussions or pull requests.
- Use the repository **Security Advisory** for private reports. The project does not promise a public disclosure timeline or SLA.
- Include the affected version, reproduction conditions, impact and suggested fix. Do not attach production credentials, private keys, real certificates or production host information.

## Release and verification

- Security fixes still go through pull requests, CI, GPG-signed tags and release gates.
- v2.0.0-rc.N keeps signed tags and source only: no GitHub Release and no Docker image.
- External security audit is not complete; do not describe the project as externally audited or production-grade secure.
- Before production use, complete an independent review, backup and rollback drill.
