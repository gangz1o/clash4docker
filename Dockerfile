# glash v3 - Mihomo 一体化 Docker 控制中心
# Go 控制面 (glashd) + 全新自研专属 UI + 官方 Mihomo 内核
# 作者: gangz1o

# ==================== 1. 前端构建（与目标架构无关） ====================
FROM --platform=$BUILDPLATFORM node:22-alpine AS web-builder

WORKDIR /src/web
RUN corepack enable && corepack prepare pnpm@10.33.0 --activate

COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

COPY web ./
RUN pnpm check

# ==================== 2. Go 控制面交叉编译（零 QEMU 模拟） ====================
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS go-builder

ARG TARGETARCH
ARG GLASH_VERSION=3.9.2
ARG GLASH_PLUGIN_STATS_URL=""

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN rm -rf ./internal/api/webdist
COPY --from=web-builder /src/web/dist ./internal/api/webdist

RUN case "${TARGETARCH}" in \
        "amd64") GOARCH=amd64 GOARM="" ;; \
        "arm64") GOARCH=arm64 GOARM="" ;; \
        "arm")   GOARCH=arm   GOARM=7 ;; \
        *) echo "Unsupported TARGETARCH: ${TARGETARCH}" && exit 1 ;; \
    esac && \
    CGO_ENABLED=0 GOOS=linux GOARCH="${GOARCH}" GOARM="${GOARM}" \
        go build -trimpath -ldflags="-s -w -X main.version=${GLASH_VERSION} -X github.com/gangz1o/clash4docker/internal/plugins.DefaultPluginStatsURL=${GLASH_PLUGIN_STATS_URL}" \
        -o /build/glashd ./cmd/glashd

# ==================== 3. 下载 Mihomo 内核（Official / Smart）与 GeoData ====================
FROM --platform=$BUILDPLATFORM alpine:3.21 AS assets-builder

ARG MIHOMO_VARIANT=official
ARG MIHOMO_VERSION=v1.19.33
ARG MIHOMO_SMART_TAG=Prerelease-Alpha
ARG MIHOMO_SMART_VERSION=latest
ARG MIHOMO_SMART_MODEL_TAG=LightGBM-Model
ARG MIHOMO_SMART_MODEL_FILE=Model.bin
ARG MIHOMO_AMD64_LEVEL=compatible
ARG TARGETARCH

RUN apk add --no-cache curl ca-certificates
WORKDIR /build

RUN set -eu && \
    case "${TARGETARCH}" in \
        "amd64") ARCH="amd64-${MIHOMO_AMD64_LEVEL}" ;; \
        "arm64") ARCH="arm64" ;; \
        "arm")   ARCH="armv7" ;; \
        *) echo "Unsupported architecture: ${TARGETARCH}" && exit 1 ;; \
    esac && \
    case "${MIHOMO_VARIANT}" in \
        "official") \
            echo "Downloading official mihomo ${MIHOMO_VERSION} for ${ARCH}..." && \
            curl -fsSL --retry 3 --retry-delay 2 \
                "https://github.com/MetaCubeX/mihomo/releases/download/${MIHOMO_VERSION}/mihomo-linux-${ARCH}-${MIHOMO_VERSION}.gz" \
                -o mihomo.gz ;; \
        "smart") \
            if [ -z "${MIHOMO_SMART_VERSION}" ] || [ "${MIHOMO_SMART_VERSION}" = "latest" ]; then \
                PATTERN="mihomo-linux-${ARCH}-alpha-smart-[0-9a-fA-F]+\.gz"; \
                SMART_ASSET=$(curl -fsSL --retry 2 -H "Accept: application/vnd.github+json" \
                    "https://api.github.com/repos/vernesong/mihomo/releases/tags/${MIHOMO_SMART_TAG}" 2>/dev/null \
                    | grep -oE "${PATTERN}" | head -n1 || true); \
                if [ -z "${SMART_ASSET}" ]; then \
                    SMART_ASSET=$(curl -fsSL --retry 3 --retry-delay 2 \
                        "https://github.com/vernesong/mihomo/releases/expanded_assets/${MIHOMO_SMART_TAG}" \
                        | grep -oE "${PATTERN}" | head -n1 || true); \
                fi; \
                if [ -z "${SMART_ASSET}" ]; then \
                    echo "Failed to resolve latest Smart mihomo asset for ${ARCH} from ${MIHOMO_SMART_TAG}" >&2 && exit 1; \
                fi; \
            else \
                SMART_ASSET="mihomo-linux-${ARCH}-${MIHOMO_SMART_VERSION}.gz"; \
            fi && \
            echo "Downloading smart mihomo ${SMART_ASSET} for ${ARCH}..." && \
            curl -fsSL --retry 3 --retry-delay 2 \
                "https://github.com/vernesong/mihomo/releases/download/${MIHOMO_SMART_TAG}/${SMART_ASSET}" \
                -o mihomo.gz ;; \
        *) echo "Unsupported MIHOMO_VARIANT: ${MIHOMO_VARIANT}" && exit 1 ;; \
    esac && \
    gunzip mihomo.gz && \
    chmod +x mihomo

RUN mkdir -p /build/geodata && \
    curl -fsSL --retry 3 --retry-delay 2 "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb" -o /build/geodata/geoip.metadb && \
    curl -fsSL --retry 3 --retry-delay 2 "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geosite.dat" -o /build/geodata/geosite.dat && \
    curl -fsSL --retry 3 --retry-delay 2 "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb" -o /build/geodata/country.mmdb && \
    curl -fsSL --retry 3 --retry-delay 2 "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/GeoLite2-ASN.mmdb" -o /build/geodata/ASN.mmdb && \
    if [ "${MIHOMO_VARIANT}" = "smart" ]; then \
        echo "Downloading LightGBM ${MIHOMO_SMART_MODEL_FILE} for smart core..." && \
        curl -fsSL --retry 3 --retry-delay 2 "https://github.com/vernesong/mihomo/releases/download/${MIHOMO_SMART_MODEL_TAG}/${MIHOMO_SMART_MODEL_FILE}" -o /build/geodata/Model.bin; \
    fi

# ==================== 4. 最终精简运行时镜像 ====================
FROM alpine:3.21

ARG GLASH_VERSION=3.9.2
ARG MIHOMO_VARIANT=official

LABEL maintainer="gangz1o"
LABEL version="${GLASH_VERSION}"
LABEL org.opencontainers.image.version="${GLASH_VERSION}"
LABEL description="glash v3 - All-in-One Mihomo Control Plane & Custom Web Console for Docker"

RUN apk add --no-cache ca-certificates tzdata bash tini curl && \
    mkdir -p /root/.config/mihomo /app/geodata /app/hooks.d /var/run

COPY --from=go-builder /build/glashd /app/glashd
COPY --from=assets-builder /build/mihomo /app/mihomo
COPY --from=assets-builder /build/geodata /app/geodata
COPY scripts/update_sub.sh /app/update_sub.sh
RUN chmod +x /app/glashd /app/mihomo /app/update_sub.sh

ENV TZ=Asia/Shanghai
ENV MIHOMO_CONFIG_DIR=/root/.config/mihomo
ENV GLASH_CORE_VARIANT=${MIHOMO_VARIANT}

# 7890: HTTP 代理 | 7891: SOCKS5 代理 | 7892: Mixed 混合代理 | 9090: glash Console & Mihomo API
# （透明网关/旁路由按需启用 7893 redir-port / 7894 tproxy-port / 1053 DNS 端口）
EXPOSE 7890 7891 7892 9090

HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
    CMD ["/app/glashd", "--healthcheck"]

ENTRYPOINT ["/sbin/tini", "--"]
CMD ["/app/glashd"]
