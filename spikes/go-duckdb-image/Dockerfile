# syntax=docker/dockerfile:1
# Spike S4: Go + embedded DuckDB + mssql + oracle_scanner in one image.
# What must move together is pinned in three places: go.mod (the Go driver,
# which fixes the DuckDB version), DUCKDB_VERSION below (must agree with it),
# and extensions.sha256 (the exact extension builds).

ARG GO_VERSION=1.27.5
ARG RUNTIME_BASE=gcr.io/distroless/cc-debian12:nonroot

FROM golang:${GO_VERSION}-bookworm AS base
WORKDIR /src
ENV CGO_ENABLED=1
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

# --- extensions: installed at build time, verified, never at run time -------
# Depends only on go.mod, the installer and the checksums, so editing the
# program does not fetch the extensions again.
FROM base AS extensions
ARG DUCKDB_VERSION=v2.0.1
ARG TARGETARCH
COPY installer/ installer/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -o /out/installer ./installer
COPY extensions.sha256 ./
RUN test "$TARGETARCH" = amd64 \
 && /out/installer /ext mssql oracle_scanner \
 && cd /ext/${DUCKDB_VERSION}/linux_amd64 \
 && sha256sum -c /src/extensions.sha256 \
 && chmod -R a+rX /ext

# --- build: cgo, linking the static libduckdb the Go driver ships -----------
FROM base AS build
COPY *.go ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -o /out/spike .

# --- runtime ----------------------------------------------------------------
FROM ${RUNTIME_BASE}
COPY --from=extensions /ext /opt/scoot/extensions
COPY --from=build /out/spike /usr/local/bin/spike
ENV SCOOT_EXT_DIR=/opt/scoot/extensions
ENTRYPOINT ["/usr/local/bin/spike"]
