# syntax=docker/dockerfile:1
#
# The scoot image (step 1 spec, section 16). Build it with `make image`, which
# also sets the version labels.
#
# What is pinned where:
#   - DuckDB: the driver line in go.mod, and nowhere else.
#   - The extensions: internal/engine/extensions.lock.
#   - The Go toolchain image and the runtime base: the two digests below.

# Where the image takes its extensions from: install (from the community
# repository) or restore (from a release's extension archive). See the two
# stages below.
ARG EXTENSIONS=install

FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS base
ARG TARGETOS
ARG TARGETARCH
RUN test "$TARGETOS/$TARGETARCH" = linux/amd64 \
 || { echo "scoot is built for linux/amd64 only, not $TARGETOS/$TARGETARCH" >&2; exit 1; }
WORKDIR /src
ENV CGO_ENABLED=1
COPY go.mod go.sum ./
# The changed drivers, which go.mod names by a replace (ADR 0019).
COPY third_party/ third_party/
RUN --mount=type=cache,target=/go/pkg/mod go mod download

# --- extensions: installed now, never at run time ---------------------------
# The installer embeds the same DuckDB as scoot and runs INSTALL ... FROM
# community for every extension in the lock, then checks each installed file
# against the lock's SHA-256; a mismatch fails the build here. Installing needs
# the community repository reachable. Only the packages the installer is built
# from are copied, so most edits to scoot do not install again.
FROM base AS extensions-tool
COPY internal/engine/ internal/engine/
COPY internal/duck/ internal/duck/
COPY internal/sqltext/ internal/sqltext/
COPY internal/tools/extensions/ internal/tools/extensions/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -buildvcs=false -o /out/extensions ./internal/tools/extensions

FROM extensions-tool AS extensions-install
RUN /out/extensions install /ext && chmod -R a+rX /ext

# A rebuild of a released version does not install: the community repository
# keeps one file per extension and DuckDB version, so a republished extension
# replaces the file the release was built with. The rebuild restores the
# directory from the archive attached to the GitHub release instead
# (`make image EXTENSION_ARCHIVE=<file>`, which sets EXTENSIONS=restore and
# supplies the archive as the extension-archive build context). The files are
# still checked against the lock, and this stage has no network.
FROM scratch AS extension-archive
FROM extensions-tool AS extensions-restore
RUN --network=none --mount=type=bind,from=extension-archive,target=/archive \
    mkdir /ext \
 && tar -xzf /archive/extensions.tar.gz -C /ext --strip-components=1 --no-same-owner \
 && /out/extensions check /ext \
 && chmod -R a+rX /ext \
 && echo "restored the extensions from the archive"

FROM extensions-${EXTENSIONS} AS extensions

# --- build: cgo, linking the static libduckdb the driver ships --------------
FROM base AS build
# The engine version: the git tag without its "v". An unstamped build is "dev".
ARG VERSION=dev
COPY cmd/ cmd/
COPY internal/ internal/
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -buildvcs=false \
      -ldflags="-s -w -X github.com/druarnfield/scoot/internal/engine.version=${VERSION}" \
      -o /out/scoot ./cmd/scoot
# The licence texts of what the binary links, from the same module list. A
# module with none fails the build.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go run ./internal/tools/licences -o /out/THIRD_PARTY_LICENCES.txt

# --- the image: the binary and the extension directory, no shell ------------
FROM gcr.io/distroless/cc-debian12:nonroot@sha256:9dac0a79194e45a7da0158a9c6da57b217585af0786db3845d1f0ec1a0dd182f
COPY --from=extensions /ext /opt/scoot/extensions
COPY --from=build /out/scoot /usr/local/bin/scoot
COPY --from=build /out/THIRD_PARTY_LICENCES.txt /opt/scoot/THIRD_PARTY_LICENCES.txt
# The public CAs the base ships. A site replaces them by mounting its own
# bundle and setting SSL_CERT_FILE to it.
ENV SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
WORKDIR /project
ENTRYPOINT ["/usr/local/bin/scoot"]
