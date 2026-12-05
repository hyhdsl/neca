# syntax=docker/dockerfile:1
#
# neca 运行镜像（v3：仅 CLI；TUI/Web 不在 v3.0）。
# lite 为默认 target：静态 neca + openssl/ca-certificates + docker CLI。
FROM docker:27-cli AS dockercli

FROM debian:bookworm-slim AS base

ARG TARGETARCH=amd64
LABEL org.opencontainers.image.title="neca" \
      org.opencontainers.image.description="Neka credential manager for deployed VPN services" \
      org.opencontainers.image.licenses="AGPL-3.0-only" \
      org.opencontainers.image.source="https://github.com/hyhdsl/neca"

RUN apt-get update \
 && apt-get install -y --no-install-recommends openssl ca-certificates \
 && rm -rf /var/lib/apt/lists/*

# 只复制静态 docker CLI；使用 docker exec 控制容器化 VPN 时需要。
COPY --from=dockercli /usr/local/bin/docker /usr/local/bin/docker

WORKDIR /opt/ipsec

FROM base AS lite
COPY dist/neca-linux-${TARGETARCH} /usr/local/bin/neca
RUN chmod 0755 /usr/local/bin/neca
ENTRYPOINT ["/usr/local/bin/neca"]
CMD ["help"]
