FROM golang:1.27.5-alpine3.25@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

ARG UPSTREAM_REF=v3.27.3
ARG UPSTREAM_SHA=4bc8b5de314532a03d5a02fedbed919adb8740eb

# Package versions follow the pinned builder image.
# hadolint ignore=DL3018
RUN apk add --no-cache \
      bash gcc git libcbor-dev libfido2-dev libsecret-dev make musl-dev openssl-dev pkgconf

WORKDIR /build
SHELL ["/bin/ash", "-eo", "pipefail", "-c"]
RUN REF="${UPSTREAM_SHA:-$UPSTREAM_REF}" \
    && git init -q . \
    && git remote add origin https://github.com/ProtonMail/proton-bridge.git \
    && git fetch -q --depth 1 origin "$REF" \
    && git checkout -q FETCH_HEAD \
    && if [ -n "$UPSTREAM_SHA" ]; then test "$(git rev-parse HEAD)" = "$UPSTREAM_SHA"; fi \
    && for spec in \
      golang.org/x/crypto@v0.62.0 \
      golang.org/x/net@v0.65.0 \
      golang.org/x/text@v0.45.0 \
      google.golang.org/grpc@v1.86.0; do \
      mod="${spec%@*}"; min="${spec#*@}"; \
      cur="$(go list -m -f '{{.Version}}' "$mod")" || exit 1; \
      if [ "$(printf '%s\n%s\n' "$cur" "$min" | sort -V | head -n1)" != "$min" ]; then \
        go get "$mod@$min" || exit 1; \
      fi; \
    done \
    && go mod tidy \
    && make build-nogui

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

ARG UPSTREAM_REF=v3.27.3
ARG UPSTREAM_SHA=4bc8b5de314532a03d5a02fedbed919adb8740eb
LABEL org.opencontainers.image.title="Unofficial Proton Mail Bridge container" \
      org.opencontainers.image.description="Unofficial community build of Proton Mail Bridge with patched Go module versions. Not affiliated with or endorsed by Proton AG." \
      org.opencontainers.image.vendor="siutsin" \
      org.opencontainers.image.version="$UPSTREAM_REF" \
      org.opencontainers.image.revision="$UPSTREAM_SHA" \
      org.opencontainers.image.licenses="GPL-3.0-or-later" \
      org.opencontainers.image.source="https://github.com/siutsin/proton-mail-mcp" \
      org.opencontainers.image.documentation="https://github.com/siutsin/proton-mail-mcp#bridge-image"

# Package versions follow the pinned Alpine release.
# hadolint ignore=DL3018
RUN apk upgrade --no-cache \
    && apk add --no-cache \
      ca-certificates gpg gpg-agent libfido2 libsecret pass

COPY --from=builder /build/bridge /usr/local/bin/bridge
COPY --from=builder /build/LICENSE /usr/share/doc/proton-bridge/LICENSE
COPY --from=builder /build/COPYING_NOTES.md /usr/share/doc/proton-bridge/COPYING_NOTES.md
COPY entrypoint.sh /usr/local/bin/entrypoint.sh

RUN mkdir -p /data && chown 1000:1000 /data && chmod 700 /data

ENV HOME=/data
USER 1000:1000
ENTRYPOINT ["sh", "/usr/local/bin/entrypoint.sh"]
CMD ["--noninteractive"]
