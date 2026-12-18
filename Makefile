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

# The test databases of compose.yaml: where they listen and their throwaway
# password. `make test-integration` hands these to the tests; point the
# SCOOT_TEST_* variables at other servers to run the same tests there.
SCOOT_TEST_DB_PASSWORD    ?= Scoot-test-0nly
SCOOT_TEST_MSSQL_PORT     ?= 11433
SCOOT_TEST_MSSQL2017_PORT ?= 11434
SCOOT_TEST_ORACLE_PORT    ?= 11521
COMPOSE = SCOOT_TEST_DB_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' SCOOT_TEST_MSSQL_PORT=$(SCOOT_TEST_MSSQL_PORT) \
  SCOOT_TEST_MSSQL2017_PORT=$(SCOOT_TEST_MSSQL2017_PORT) SCOOT_TEST_ORACLE_PORT=$(SCOOT_TEST_ORACLE_PORT) \
  docker compose -f compose.yaml

.PHONY: check schemas extensions test databases databases-down test-integration test-crash image test-image

# The build tag that puts the crash-safety tests' stage points into scoot.
# Nothing that is released is built with it.
STAGE_POINTS_TAG = scoot_stagepoints

## check: formatting and vet
check:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	go vet ./...
	go vet -tags $(STAGE_POINTS_TAG) ./...

## schemas: regenerate the published JSON Schemas from the Go types
schemas:
	go run ./internal/tools/schemas schemas

## extensions: install the locked extensions for the tests (needs the network once)
extensions:
	@go run ./internal/tools/extensions check "$(SCOOT_EXTENSION_DIR)" >/dev/null 2>&1 \
	  || go run ./internal/tools/extensions install "$(SCOOT_EXTENSION_DIR)"

## test: the Go tests, with the real extensions; the tests that need a database skip themselves
test: extensions
	go test ./...

## databases: start the test databases and wait until each answers
databases:
	$(COMPOSE) up --detach --wait --wait-timeout 300

## databases-down: stop the test databases and delete their data
databases-down:
	$(COMPOSE) down --volumes

# The variables that point the tests at the databases of compose.yaml.
DATABASE_ENV = SCOOT_TEST_REQUIRE_DATABASES=1 \
	SCOOT_TEST_MSSQL_HOST=127.0.0.1 SCOOT_TEST_MSSQL_PORT=$(SCOOT_TEST_MSSQL_PORT) \
	SCOOT_TEST_MSSQL_USER=sa SCOOT_TEST_MSSQL_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' \
	SCOOT_TEST_MSSQL2017_HOST=127.0.0.1 SCOOT_TEST_MSSQL2017_PORT=$(SCOOT_TEST_MSSQL2017_PORT) \
	SCOOT_TEST_MSSQL2017_USER=sa SCOOT_TEST_MSSQL2017_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' \
	SCOOT_TEST_ORACLE_HOST=127.0.0.1 SCOOT_TEST_ORACLE_PORT=$(SCOOT_TEST_ORACLE_PORT) \
	SCOOT_TEST_ORACLE_SERVICE=XEPDB1 SCOOT_TEST_ORACLE_USER=system SCOOT_TEST_ORACLE_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)'

# The crash-safety tests, in a build with the stage points in it.
CRASH_TESTS = $(DATABASE_ENV) go test -count=1 -tags $(STAGE_POINTS_TAG) -run '^TestCrash' ./internal/engine/local/

## test-integration: every Go test against the test databases, then the crash-safety tests; a database that is missing fails
test-integration: extensions databases
	$(DATABASE_ENV) go test -count=1 ./...
	$(CRASH_TESTS)

## test-crash: only the crash-safety tests, which kill a run at each stage point
test-crash: extensions databases
	$(CRASH_TESTS)

## image: build the image locally, as CI does (EXTENSION_ARCHIVE=<file> to rebuild a release)
image:
	SCOOT_EXTENSION_ARCHIVE="$(EXTENSION_ARCHIVE)" scripts/build-image.sh "$(IMAGE):$(TAG)" "$(VERSION)"

## test-image: build the image and run the tests that drive it, against the test databases
test-image: image extensions databases
	$(DATABASE_ENV) SCOOT_IMAGE="$(IMAGE):$(TAG)" SCOOT_IMAGE_VERSION="$(VERSION)" go test -count=1 -run '^TestImage' ./cmd/scoot/
