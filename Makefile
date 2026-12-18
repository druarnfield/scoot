# The engine version is the git tag on HEAD without its "v" (v1.2.3 -> 1.2.3).
# With no tag on HEAD the build is unstamped and reports "dev".
VERSION ?= $(shell git describe --tags --exact-match --match 'v[0-9]*' 2>/dev/null | sed 's/^v//')
ifeq ($(strip $(VERSION)),)
VERSION := dev
endif

# The image tag is exactly the version. There is no `latest`.
IMAGE ?= scoot
TAG   ?= $(VERSION)

# Where the tests load the extensions from: a directory filled by the same
# install the image build runs. Point it elsewhere to share one between
# checkouts.
SCOOT_EXTENSION_DIR ?= $(CURDIR)/.cache/extensions
export SCOOT_EXTENSION_DIR

# A release's extension archive. When set, `make image` restores the extensions
# from it and does not install them: how a released version is rebuilt.
EXTENSION_ARCHIVE ?= $(SCOOT_EXTENSION_ARCHIVE)

.PHONY: check schemas extensions test image test-image

## check: formatting and vet
check:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	go vet ./...

## schemas: regenerate the published JSON Schemas from the Go types
schemas:
	go run ./internal/tools/schemas schemas

## extensions: install the locked extensions for the tests (needs the network once)
extensions:
	@go run ./internal/tools/extensions check "$(SCOOT_EXTENSION_DIR)" >/dev/null 2>&1 \
	  || go run ./internal/tools/extensions install "$(SCOOT_EXTENSION_DIR)"

## test: the Go tests, with the real extensions
test: extensions
	go test ./...

## image: build the image locally, as CI does (EXTENSION_ARCHIVE=<file> to rebuild a release)
image:
	SCOOT_EXTENSION_ARCHIVE="$(EXTENSION_ARCHIVE)" scripts/build-image.sh "$(IMAGE):$(TAG)" "$(VERSION)"

## test-image: build the image and run the tests that drive it
test-image: image
	SCOOT_IMAGE="$(IMAGE):$(TAG)" SCOOT_IMAGE_VERSION="$(VERSION)" go test -count=1 -run '^TestImage' ./cmd/scoot/
