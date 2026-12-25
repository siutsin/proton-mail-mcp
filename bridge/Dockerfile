FROM --platform=$BUILDPLATFORM golang:1.27-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS builder

ARG UPSTREAM_REF=v3.27.3
ARG UPSTREAM_SHA=4bc8b5de314532a03d5a02fedbed919adb8740eb
ARG BUILDARCH
ARG TARGETARCH

# Package versions follow the pinned base image.
# hadolint ignore=DL3008
RUN case "$BUILDARCH-$TARGETARCH" in \
      amd64-arm64) gcc="gcc-aarch64-linux-gnu" ;; \
      arm64-amd64) gcc="gcc-x86-64-linux-gnu" ;; \
      *) gcc=gcc ;; \
    esac \
    && dpkg --add-architecture "$TARGETARCH" \
    && apt-get update && apt-get install -y --no-install-recommends \
      dpkg-dev "$gcc" pkg-config \
      "libcbor-dev:$TARGETARCH" "libfido2-dev:$TARGETARCH" "libsecret-1-dev:$TARGETARCH" \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /build
RUN REF="${UPSTREAM_SHA:-$UPSTREAM_REF}" \
    && git init -q . \
    && git remote add origin https://github.com/ProtonMail/proton-bridge.git \
    && git fetch -q --depth 1 origin "$REF" \
    && git checkout -q FETCH_HEAD \
    && if [ -n "$UPSTREAM_SHA" ]; then test "$(git rev-parse HEAD)" = "$UPSTREAM_SHA"; fi \
    && triple="$(dpkg-architecture -a"$TARGETARCH" -qDEB_HOST_MULTIARCH)" \
    && GOARCH="$TARGETARCH" CC="$triple-gcc" \
      PKG_CONFIG_LIBDIR="/usr/lib/$triple/pkgconfig:/usr/share/pkgconfig" \
      make build-nogui VERSION="$UPSTREAM_REF"

FROM debian:bookworm-slim@sha256:8fc23199a66929a35c183c2592c022cd5a99f07fd512fc0e1b9cee4b7329fe2c

ARG UPSTREAM_REF=v3.27.3
ARG UPSTREAM_SHA=4bc8b5de314532a03d5a02fedbed919adb8740eb
LABEL org.opencontainers.image.title="Unofficial Proton Mail Bridge container" \
      org.opencontainers.image.description="Unofficial community build of unmodified Proton Mail Bridge. Not affiliated with or endorsed by Proton AG." \
      org.opencontainers.image.vendor="siutsin" \
      org.opencontainers.image.version="$UPSTREAM_REF" \
      org.opencontainers.image.revision="$UPSTREAM_SHA" \
      org.opencontainers.image.licenses="GPL-3.0-or-later" \
      org.opencontainers.image.source="https://github.com/siutsin/proton-mail-mcp" \
      org.opencontainers.image.documentation="https://github.com/siutsin/proton-mail-mcp#bridge-image"

# Package versions follow the pinned base image.
# hadolint ignore=DL3008
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates gnupg libfido2-1 libsecret-1-0 pass \
    && rm -rf /var/lib/apt/lists/*

COPY --from=builder /build/bridge /usr/local/bin/bridge
COPY --from=builder /build/LICENSE /usr/share/doc/proton-bridge/LICENSE
COPY --from=builder /build/COPYING_NOTES.md /usr/share/doc/proton-bridge/COPYING_NOTES.md
COPY entrypoint.sh /usr/local/bin/entrypoint.sh

RUN mkdir -p /data && chown 1000:1000 /data && chmod 700 /data

ENV HOME=/data
USER 1000:1000
ENTRYPOINT ["sh", "/usr/local/bin/entrypoint.sh"]
CMD ["--noninteractive"]
