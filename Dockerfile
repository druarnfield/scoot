# syntax=docker/dockerfile:1
#
# The Linux binary, and the scoot image around it (step 1 spec, section 16;
# ADR 0013). Build it with `make image`, which also sets the version labels.
#
# The binary is built once, here, on Enterprise Linux 9, whose glibc and
# libstdc++ are the oldest it must run on. The file in the image is the file a
# release publishes: scripts/pack-release.sh takes it out of the image.
#
# What is pinned where:
#   - DuckDB: the driver line in go.mod, and nowhere else.
#   - The builder and the runtime base: the two digests below.
#   - Go: GO_VERSION and GO_SHA256 below. The Windows binary is built with the
#     same version (.github/workflows/).

FROM almalinux:9@sha256:02df05719ef287ebd0df0a1eedb9172a00bd70703aed7b25660e426b8e0d6047 AS base
ARG TARGETOS
ARG TARGETARCH
RUN test "$TARGETOS/$TARGETARCH" = linux/amd64 \
 || { echo "scoot is built for linux/amd64 only, not $TARGETOS/$TARGETARCH" >&2; exit 1; }
# The compiler comes from the distribution's repositories, which keep to one
# GCC for the whole of Enterprise Linux 9: another would raise the floor.
RUN dnf install -y --setopt=install_weak_deps=False gcc-c++ \
 && dnf clean all \
 && test "$(gcc -dumpversion)" = 11 && gcc --version
ARG GO_VERSION=1.27.5
ARG GO_SHA256=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
RUN curl -fsSL --retry 3 -o /tmp/go.tar.gz "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" \
 && echo "${GO_SHA256}  /tmp/go.tar.gz" | sha256sum -c - \
 && tar -C /usr/local -xzf /tmp/go.tar.gz \
 && rm /tmp/go.tar.gz
# GOTOOLCHAIN: the pinned Go and never another it would download.
ENV PATH=/usr/local/go/bin:$PATH GOPATH=/go GOTOOLCHAIN=local CGO_ENABLED=1
WORKDIR /src
COPY go.mod go.sum ./
# The changed drivers, which go.mod names by a replace (ADR 0019).
COPY third_party/ third_party/
RUN --mount=type=cache,target=/go/pkg/mod go mod download

# --- build: cgo, linking the static libduckdb the driver ships --------------
FROM base AS build
# The engine version: the git tag without its "v". An unstamped build is "dev".
ARG VERSION=dev
COPY cmd/ cmd/
COPY internal/ internal/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,id=scoot-el9-go-build,target=/root/.cache/go-build \
    go build -trimpath -buildvcs=false \
      -ldflags="-s -w -X github.com/druarnfield/scoot/internal/engine.version=${VERSION}" \
      -o /out/scoot ./cmd/scoot
# The licence texts of what the binary links, from the same module list. A
# module with none fails the build.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,id=scoot-el9-go-build,target=/root/.cache/go-build \
    go run ./internal/tools/licences -o /out/THIRD_PARTY_LICENCES.txt

# --- the image: the binary, its licence and the licence texts, no shell -----
FROM gcr.io/distroless/cc-debian12:nonroot@sha256:9dac0a79194e45a7da0158a9c6da57b217585af0786db3845d1f0ec1a0dd182f
COPY --from=build /out/scoot /usr/local/bin/scoot
COPY --from=build /out/THIRD_PARTY_LICENCES.txt /opt/scoot/THIRD_PARTY_LICENCES.txt
# Scoot's own licence and notice (#235).
COPY LICENSE NOTICE /opt/scoot/
# The public CAs the base ships. A site supplies its own by mounting a bundle
# and setting SSL_CERT_FILE to it (docs/how-to/connect-to-a-sql-server-whose-certificate-is-refused.md).
ENV SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
WORKDIR /project
ENTRYPOINT ["/usr/local/bin/scoot"]
