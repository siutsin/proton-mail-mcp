FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

ARG UPSTREAM_REF=dev
ARG TARGETARCH

WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux GOARCH="$TARGETARCH" go build -trimpath \
      -ldflags="-s -w -X main.version=$UPSTREAM_REF" -o /out/proton-mail-mcp ./cmd/proton-mail-mcp

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

# Source commit in this repository, set at build time.
ARG UPSTREAM_SHA=
LABEL org.opencontainers.image.revision="$UPSTREAM_SHA"

COPY --from=builder /out/proton-mail-mcp /proton-mail-mcp
USER 1000:1000
# Attachments pass through memory.
ENV GOMEMLIMIT=100MiB
EXPOSE 8080
ENTRYPOINT ["/proton-mail-mcp"]
