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
SCOOT_TEST_ORACLE_CODEPAGE_PORT ?= 11522
SCOOT_TEST_ORACLE_TCPS_PORT ?= 11523
COMPOSE = SCOOT_TEST_DB_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' SCOOT_TEST_MSSQL_PORT=$(SCOOT_TEST_MSSQL_PORT) \
  SCOOT_TEST_MSSQL2017_PORT=$(SCOOT_TEST_MSSQL2017_PORT) SCOOT_TEST_ORACLE_PORT=$(SCOOT_TEST_ORACLE_PORT) \
  SCOOT_TEST_ORACLE_CODEPAGE_PORT=$(SCOOT_TEST_ORACLE_CODEPAGE_PORT) \
  SCOOT_TEST_ORACLE_TCPS_PORT=$(SCOOT_TEST_ORACLE_TCPS_PORT) \
  docker compose -f compose.yaml

# The lint `make check` runs: golangci-lint at exactly this version, with the
# checks of .golangci.yml. `make check` downloads the release once, verifies it
# against the hash here and keeps it under .cache/bin; CI does the same, so
# every machine lints with the same linter. To move to another version, change
# the version and the hash of each platform's archive (the release's
# checksums.txt) together.
GOLANGCI_LINT_VERSION = 2.16.0
GOLANGCI_LINT_SHA256_linux_amd64  = 9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758
GOLANGCI_LINT_SHA256_linux_arm64  = 528fd13315d32c624407cbd1f8e0193cbb469c3911ff5c998fbc5a40091e1066
GOLANGCI_LINT_SHA256_darwin_amd64 = 7710ab59de86192b35ec8426689c2f872a76ee4bd9bb32d1b5250a46bcdbe073
GOLANGCI_LINT_SHA256_darwin_arm64 = 8f3104e0d219eab74e020263cc3b7a19f5b8868bbf4778ccce2eaaa86bfe5bcf
GOLANGCI_LINT_PLATFORM := $(shell go env GOOS)_$(shell go env GOARCH)
GOLANGCI_LINT_ARCHIVE   = golangci-lint-$(GOLANGCI_LINT_VERSION)-$(subst _,-,$(GOLANGCI_LINT_PLATFORM))
GOLANGCI_LINT           = $(CURDIR)/.cache/bin/golangci-lint-$(GOLANGCI_LINT_VERSION)

.PHONY: check lint third-party schemas licences extensions test databases databases-down database-codepage database-codepage-stop test-integration test-crash test-race test-one test-one-codepage test-one-usage test-oracle-floor test-mssql-floor image test-image test-ssas test-ssas-large test-ssas-dropped test-ssas-parity test-cutover test-cutover-codepage bench-ssas bench-ssas-compare bench-ssas-profile

# The build tag that puts the crash-safety tests' stage points into scoot.
# Nothing that is released is built with it.
STAGE_POINTS_TAG = scoot_stagepoints

# What gofmt reads: scoot's own files. The changed drivers in third_party/
# are other modules, which go vet and the lint pass by as well; the rebuild
# check holds them instead.
GOFMT_PATHS = $(wildcard *.go) $(filter-out third_party/,$(wildcard */))

## check: formatting, vet and lint
check: lint
	@test -z "$$(gofmt -l $(GOFMT_PATHS))" || { echo "gofmt needed:"; gofmt -l $(GOFMT_PATHS); exit 1; }
	go vet ./...
	go vet -tags $(STAGE_POINTS_TAG) ./...

## lint: golangci-lint at the pinned version, over the code built both without and with the stage points
lint: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) run ./...
	$(GOLANGCI_LINT) run --build-tags $(STAGE_POINTS_TAG) ./...

# The archive is checked against the pinned hash before anything is taken out
# of it, and the binary appears under its name only when whole.
$(GOLANGCI_LINT):
	@test -n "$(GOLANGCI_LINT_SHA256_$(GOLANGCI_LINT_PLATFORM))" \
	  || { echo "no golangci-lint hash for $(GOLANGCI_LINT_PLATFORM): add one to the Makefile"; exit 1; }
	@mkdir -p "$(@D)"
	curl -fsSL -o "$@.tar.gz" \
	  "https://github.com/golangci/golangci-lint/releases/download/v$(GOLANGCI_LINT_VERSION)/$(GOLANGCI_LINT_ARCHIVE).tar.gz"
	@echo "$(GOLANGCI_LINT_SHA256_$(GOLANGCI_LINT_PLATFORM))  $@.tar.gz" | shasum -a 256 -c - >/dev/null \
	  || { echo "$(GOLANGCI_LINT_ARCHIVE).tar.gz does not have the hash the Makefile pins"; exit 1; }
	@tar -xzf "$@.tar.gz" -O "$(GOLANGCI_LINT_ARCHIVE)/golangci-lint" > "$@.part" && chmod +x "$@.part" && mv "$@.part" "$@"

# The changed drivers (ADR 0019): every directory of third_party/ but the
# patches beside each.
THIRD_PARTY = $(filter-out %.patches/,$(wildcard third_party/*/))

## third-party: rebuild each changed driver from the Go proxy's module and its patches and fail on any difference; then build each for linux/amd64 and windows/amd64
third-party:
	go run ./internal/tools/thirdparty check .
	@set -e; for dir in $(THIRD_PARTY); do \
	  echo "building $$dir for linux/amd64 and windows/amd64"; \
	  (cd "$$dir" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./... \
	    && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...); \
	done

## schemas: regenerate the published JSON Schemas from the Go types
schemas:
	go run ./internal/tools/schemas schemas

# The platform of the binary the licence texts go with, and where they are
# written: a release generates the file and it is never committed.
LICENCES_GOOS   ?= linux
LICENCES_GOARCH ?= amd64
LICENCES        ?= .cache/THIRD_PARTY_LICENCES.txt

## licences: write the licence texts of every module linked into scoot: make licences LICENCES_GOOS=windows
licences:
	go run ./internal/tools/licences -goos $(LICENCES_GOOS) -goarch $(LICENCES_GOARCH) -o "$(LICENCES)"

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

## database-codepage: start the opt-in Oracle whose character set is not UTF-8 and wait until it answers; its first start takes about two minutes
database-codepage:
	$(COMPOSE) --profile oracle-codepage up --detach --wait --wait-timeout 1800 oracle-codepage

## database-codepage-stop: stop the opt-in Oracle and keep its data
database-codepage-stop:
	$(COMPOSE) --profile oracle-codepage stop oracle-codepage

# The variables that point the tests at the databases of compose.yaml.
DATABASE_ENV = SCOOT_TEST_REQUIRE_DATABASES=1 \
	SCOOT_TEST_MSSQL_HOST=127.0.0.1 SCOOT_TEST_MSSQL_PORT=$(SCOOT_TEST_MSSQL_PORT) \
	SCOOT_TEST_MSSQL_USER=sa SCOOT_TEST_MSSQL_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' \
	SCOOT_TEST_MSSQL2017_HOST=127.0.0.1 SCOOT_TEST_MSSQL2017_PORT=$(SCOOT_TEST_MSSQL2017_PORT) \
	SCOOT_TEST_MSSQL2017_USER=sa SCOOT_TEST_MSSQL2017_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' \
	SCOOT_TEST_ORACLE_HOST=127.0.0.1 SCOOT_TEST_ORACLE_PORT=$(SCOOT_TEST_ORACLE_PORT) \
	SCOOT_TEST_ORACLE_TCPS_PORT=$(SCOOT_TEST_ORACLE_TCPS_PORT) \
	SCOOT_TEST_ORACLE_SERVICE=XEPDB1 SCOOT_TEST_ORACLE_USER=system SCOOT_TEST_ORACLE_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)'

# The race detector slows scoot's own code several times over, and the
# largest package runs for minutes without it: go test's ten minutes for one
# package is not enough on a slow machine.
RACE_TIMEOUT ?= 30m

# The crash-safety tests, in a build with the stage points in it.
CRASH_TESTS = $(DATABASE_ENV) go test -count=1 -tags $(STAGE_POINTS_TAG) -run '^TestCrash' ./internal/engine/local/

## test-integration: every Go test against the test databases, then the crash-safety tests; a database that is missing fails
test-integration: extensions databases
	$(DATABASE_ENV) go test -count=1 ./...
	$(CRASH_TESTS)

## test-race: every Go test against the test databases, under the race detector
test-race: extensions databases
	$(DATABASE_ENV) go test -race -count=1 -timeout $(RACE_TIMEOUT) ./...

## test-crash: only the crash-safety tests, which kill a run at each stage point
test-crash: extensions databases
	$(CRASH_TESTS)

## test-one: the tests of one package that a pattern names, against the test databases: make test-one RUN='^TestName$$' PKG=./internal/mssql
test-one: test-one-usage extensions databases
	$(DATABASE_ENV) go test -count=1 -run '$(value RUN)' $(PKG)

## test-oracle-floor: the Oracle read floor, scoot's read beside the oracle_scanner extension's on three tables (docs/maintainers/benchmarks.md); ROWS is the fact table's rows, 5000000 for the spec's sizes: make test-oracle-floor ROWS=500000
ROWS ?= 5000000
test-oracle-floor: extensions databases
	$(DATABASE_ENV) SCOOT_ORACLE_FLOOR_ROWS=$(ROWS) go test -count=1 -v -timeout 40m -run '^TestOracleReadFloor$$' ./internal/oracle

## test-mssql-floor: the SQL Server read floor, scoot's read beside the mssql extension's mssql_scan on three tables (docs/maintainers/benchmarks.md); ROWS is the fact table's rows, 5000000 for the spec's sizes: make test-mssql-floor ROWS=500000
test-mssql-floor: extensions databases
	$(DATABASE_ENV) SCOOT_MSSQL_FLOOR_ROWS=$(ROWS) go test -count=1 -v -timeout 40m -run '^TestSQLServerReadFloor$$' ./internal/mssql

## test-one-codepage: as test-one, with the Oracle tests reading the opt-in Oracle whose character set is not UTF-8
test-one-codepage: test-one-usage extensions databases database-codepage
	$(DATABASE_ENV) SCOOT_TEST_ORACLE_PORT=$(SCOOT_TEST_ORACLE_CODEPAGE_PORT) SCOOT_TEST_ORACLE_SERVICE=FREEPDB1 SCOOT_TEST_ORACLE_TCPS_PORT= go test -count=1 -run '$(value RUN)' $(PKG)

test-one-usage:
	@test -n '$(value RUN)' && test -n "$(PKG)" \
	  || { echo "usage: make test-one RUN='<pattern>' PKG=./internal/<package>"; exit 2; }

## image: build the image locally, as CI does (EXTENSION_ARCHIVE=<file> to rebuild a release)
image:
	SCOOT_EXTENSION_ARCHIVE="$(EXTENSION_ARCHIVE)" scripts/build-image.sh "$(IMAGE):$(TAG)" "$(VERSION)"

## test-image: build the image and run the tests that drive it, against the test databases
test-image: image extensions databases
	$(DATABASE_ENV) SCOOT_IMAGE="$(IMAGE):$(TAG)" SCOOT_IMAGE_VERSION="$(VERSION)" go test -count=1 -run '^TestImage' ./cmd/scoot/

# The tests against real SSAS on the Azure test VM, from the dev machine and
# by hand: no CI job runs them. Read docs/agents/ssas-vm.md first. The script
# gives the tests the VM's variables from ~/ssas/connection.env and takes its
# address, account and password out of what they print.
SSAS_VM = scripts/ssas-vm.sh

## test-ssas: the live SSAS suite and the client's VM cases, against the SSAS test VM
test-ssas:
	$(SSAS_VM) go test -count=1 -v -timeout 30m -run '^Test(Shared|Live|VM)' ./internal/xmla

## test-ssas-large: a result of several GB from the SSAS test VM, with a flat Go heap
test-ssas-large:
	$(SSAS_VM) go test -count=1 -v -timeout 0 -run '^TestVM' ./internal/ssas

## test-ssas-dropped: a run from the SSAS test VM into the test SQL Server whose socket is cut, and which recovers
test-ssas-dropped: extensions databases
	@$(DATABASE_ENV) $(SSAS_VM) go test -count=1 -v -timeout 30m -run '^TestVM' ./internal/engine/local

# PARITY is what follows the harness's query set: -timed, -profile FILE or
# -verdict (_parity/README.md).
PARITY ?=

## test-ssas-parity: the parity harness, the fork and scoot compared over the fixed query set, against the SSAS test VM: make test-ssas-parity PARITY=-timed
test-ssas-parity:
	cd _parity && ../$(SSAS_VM) --file-variables go run . -queries queries $(PARITY)

# The parity harness of the Go drivers' cutovers (_cutover/README.md).
# BEFORE and AFTER are two images; _cutover/build.sh makes one of a commit.
# CUTOVER_TESTS names part of the fixed set: '^TestParity$$/^oracle$$'.
CUTOVER_TESTS ?= ^TestParity$$
CUTOVER = cd _cutover && $(DATABASE_ENV) $(1) CUTOVER_BEFORE='$(BEFORE)' CUTOVER_AFTER='$(AFTER)' go test -count=1 -v -timeout 40m -run '$(value CUTOVER_TESTS)' .

## test-cutover: the parity harness, the same pipelines through two images and the targets compared, against the test databases: make test-cutover BEFORE=<image> AFTER=<image>
test-cutover: test-cutover-usage extensions databases
	$(call CUTOVER)

## test-cutover-codepage: as test-cutover, the Oracle pipelines alone, reading the opt-in Oracle whose character set is not UTF-8
test-cutover-codepage: CUTOVER_TESTS = ^TestParity$$/^oracle$$
test-cutover-codepage: test-cutover-usage extensions databases database-codepage
	$(call CUTOVER,SCOOT_TEST_ORACLE_PORT=$(SCOOT_TEST_ORACLE_CODEPAGE_PORT) SCOOT_TEST_ORACLE_SERVICE=FREEPDB1)

.PHONY: test-cutover-usage
test-cutover-usage:
	@test -n '$(BEFORE)' && test -n '$(AFTER)' \
	  || { echo "usage: make test-cutover BEFORE=<image> AFTER=<image> (_cutover/README.md)"; exit 2; }

# The SSAS benchmarks (docs/maintainers/benchmarks.md). They read from the fake
# server on loopback and are run by hand: no test and no CI job runs them.
# BENCH_ROWS is the rows of each reply of the client alone, and
# BENCH_EXTRACT_ROWS those of the whole extract; BENCH is a `go test -bench`
# pattern.
BENCH              ?= .
BENCH_ROWS         ?= 1000000
BENCH_EXTRACT_ROWS ?= 10000000
BENCH_ENV = SCOOT_BENCH_ROWS=$(BENCH_ROWS) SCOOT_BENCH_EXTRACT_ROWS=$(BENCH_EXTRACT_ROWS)
BENCH_PACKAGES = ./internal/xmla ./internal/ssas

# Comparing takes many turns of both versions, so its replies are shorter.
BENCH_BASE                 ?= main
BENCH_COUNT                ?= 6
bench-ssas-compare: BENCH_ROWS         = 100000
bench-ssas-compare: BENCH_EXTRACT_ROWS = 200000

BENCH_PROFILES ?= $(CURDIR)/.cache/bench

## bench-ssas: the SSAS benchmarks, one turn of each: make bench-ssas BENCH=Client/wide BENCH_ROWS=100000
bench-ssas:
	$(BENCH_ENV) go test -p 1 -timeout 0 -run '^$$' -bench '$(value BENCH)' -benchtime 1x $(BENCH_PACKAGES)

## bench-ssas-compare: the SSAS benchmarks of BENCH_BASE (main) and of the working tree by turns, through benchstat
bench-ssas-compare:
	$(BENCH_ENV) scripts/bench-ssas-compare.sh '$(BENCH_BASE)' '$(value BENCH)' $(BENCH_COUNT)

## bench-ssas-profile: the SSAS benchmarks with a CPU and a heap profile of each package, the fake server's functions left out of what is printed
bench-ssas-profile:
	@mkdir -p "$(BENCH_PROFILES)"
	@set -e; for package in $(BENCH_PACKAGES); do \
	  out="$(BENCH_PROFILES)/$$(basename $$package)"; \
	  $(BENCH_ENV) go test -timeout 0 -run '^$$' -bench '$(value BENCH)' -benchtime 1x \
	    -cpuprofile "$$out.cpu" -memprofile "$$out.heap" -o "$$out.test" $$package; \
	  go tool pprof -top -nodecount 25 -ignore '/xmlatest\.' "$$out.test" "$$out.cpu"; \
	  echo "profiles: $$out.cpu and $$out.heap (go tool pprof -http : -ignore '/xmlatest\.' $$out.test $$out.cpu)"; \
	done
