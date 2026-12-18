# syntax=docker/dockerfile:1
# Spike: certificate verification by the mssql extension in the distroless
# image. Same build as spikes/go-duckdb-image, with only mssql installed.

ARG GO_VERSION=1.27.5
ARG RUNTIME_BASE=gcr.io/distroless/cc-debian12:nonroot

FROM golang:${GO_VERSION}-bookworm AS base
WORKDIR /src
ENV CGO_ENABLED=1
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

FROM base AS extensions
ARG DUCKDB_VERSION=v2.0.1
ARG TARGETARCH
COPY installer/ installer/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -o /out/installer ./installer
COPY extensions.sha256 ./
RUN test "$TARGETARCH" = amd64 \
 && /out/installer /ext mssql \
 && cd /ext/${DUCKDB_VERSION}/linux_amd64 \
 && sha256sum -c /src/extensions.sha256 \
 && chmod -R a+rX /ext

FROM base AS build
COPY *.go ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/probe .

FROM ${RUNTIME_BASE}
COPY --from=extensions /ext /opt/scoot/extensions
COPY --from=build /out/probe /usr/local/bin/probe
ENTRYPOINT ["/usr/local/bin/probe"]
