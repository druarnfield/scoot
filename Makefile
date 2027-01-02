# The engine version is the git tag on HEAD without its "v" (v1.2.3 -> 1.2.3).
# With no tag on HEAD the build is unstamped and reports "dev".
VERSION ?= $(shell git describe --tags --exact-match --match 'v[0-9]*' 2>/dev/null | sed 's/^v//')
ifeq ($(strip $(VERSION)),)
VERSION := dev
endif

# The image tag is exactly the version. There is no `latest`.
IMAGE ?= scoot
TAG   ?= $(VERSION)

# The test databases of compose.yaml: where they listen and their throwaway
# password. `make test-integration` hands these to the tests; point the
# SCOOT_TEST_* variables at other servers to run the same tests there.
#
# DATABASE_SET picks a set of containers. Set 1 is the default and is shared
# by every worktree of the machine. Any other, 2 to 9, is a compose project of
# its own on its own ports, for a run that must not share: 2 listens on 12433
# where 1 listens on 11433. Give it on every call: make test-one DATABASE_SET=2.
DATABASE_SET ?= 1
ifeq ($(filter $(DATABASE_SET),1 2 3 4 5 6 7 8 9),)
$(error DATABASE_SET is "$(DATABASE_SET)": it must be a number from 1 to 9)
endif
ifneq ($(DATABASE_SET),1)
export COMPOSE_PROJECT_NAME = scoot-test-$(DATABASE_SET)
endif
SCOOT_TEST_DB_PASSWORD    ?= Scoot-test-0nly
SCOOT_TEST_MSSQL_PORT     ?= 1$(DATABASE_SET)433
SCOOT_TEST_MSSQL2017_PORT ?= 1$(DATABASE_SET)434
SCOOT_TEST_ORACLE_PORT    ?= 1$(DATABASE_SET)521
SCOOT_TEST_ORACLE_CODEPAGE_PORT ?= 1$(DATABASE_SET)522
SCOOT_TEST_ORACLE_TCPS_PORT ?= 1$(DATABASE_SET)524
SCOOT_TEST_SFTP_PORT      ?= 1$(DATABASE_SET)222
# The FTP servers: explicit TLS, implicit TLS and plain. The first three
# digits of their passive ports are the set's own: a port is published under
# the number the server tells a client.
SCOOT_TEST_FTP_PORT          ?= 1$(DATABASE_SET)021
SCOOT_TEST_FTP_IMPLICIT_PORT ?= 1$(DATABASE_SET)990
SCOOT_TEST_FTP_PLAIN_PORT    ?= 1$(DATABASE_SET)121
SCOOT_TEST_FTP_PASSIVE       ?= 1$(DATABASE_SET)3
SCOOT_TEST_S3_PORT        ?= 1$(DATABASE_SET)370
SCOOT_TEST_S3_TLS_PORT    ?= 1$(DATABASE_SET)371
# Where the services find the fixtures they mount: one directory outside every
# worktree, so that compose sees the same services from each. Empty means
# compose.yaml's default, ~/.cache/scoot-test.
SCOOT_TEST_FIXTURES ?=
COMPOSE_ENV = SCOOT_TEST_DB_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' SCOOT_TEST_MSSQL_PORT=$(SCOOT_TEST_MSSQL_PORT) \
  SCOOT_TEST_MSSQL2017_PORT=$(SCOOT_TEST_MSSQL2017_PORT) SCOOT_TEST_ORACLE_PORT=$(SCOOT_TEST_ORACLE_PORT) \
  SCOOT_TEST_ORACLE_CODEPAGE_PORT=$(SCOOT_TEST_ORACLE_CODEPAGE_PORT) \
  SCOOT_TEST_ORACLE_TCPS_PORT=$(SCOOT_TEST_ORACLE_TCPS_PORT) SCOOT_TEST_SFTP_PORT=$(SCOOT_TEST_SFTP_PORT) \
  SCOOT_TEST_FTP_PORT=$(SCOOT_TEST_FTP_PORT) SCOOT_TEST_FTP_IMPLICIT_PORT=$(SCOOT_TEST_FTP_IMPLICIT_PORT) \
  SCOOT_TEST_FTP_PLAIN_PORT=$(SCOOT_TEST_FTP_PLAIN_PORT) SCOOT_TEST_FTP_PASSIVE=$(SCOOT_TEST_FTP_PASSIVE) \
  SCOOT_TEST_S3_PORT=$(SCOOT_TEST_S3_PORT) SCOOT_TEST_S3_TLS_PORT=$(SCOOT_TEST_S3_TLS_PORT) \
  $(if $(SCOOT_TEST_FIXTURES),SCOOT_TEST_FIXTURES='$(SCOOT_TEST_FIXTURES)')
COMPOSE = $(COMPOSE_ENV) docker compose -f compose.yaml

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

.PHONY: check lint lint-workflows lint-shell test-lint test-databases test-agents test-documents-only test-set-version set-version test-dev-servers test-cold-read test-dataset third-party schemas licences test databases databases-fixtures databases-guard databases-logs databases-down database-codepage database-codepage-stop database-codepage-down test-integration test-crash test-race test-one test-one-codepage test-one-usage save-records test-oracle-floor test-mssql-write-floor test-csv-read-floor test-excel-read-floor test-ssas-floor measure-run-record measure-merge measure-sweep measure-sweep-large measure-sweep-far measure-sweep-dev-servers measure-oracle-fetch measure-oracle-fetch-dev-servers image test-image test-upgrade test-ssas test-ssas-large test-ssas-dropped test-ssas-parity test-xmla-documents bench-ssas bench-ssas-compare bench-ssas-profile proof-workbooks

# The build tag that puts the crash-safety tests' stage points into scoot.
# Nothing that is released is built with it.
STAGE_POINTS_TAG = scoot_stagepoints

# The build tag of the SSAS read floor's build that measures: with it an SSAS
# read marks which of its parts it is in, and hears its reply below the seal
# (docs/maintainers/benchmarks.md). Nothing that is released is built with it.
READ_SPLIT_TAG = scoot_readsplit
# What the tag changes, and the program that is built with it.
READ_SPLIT_PACKAGES = ./internal/xmla ./internal/ssas ./internal/tablefunc ./internal/tools/ssasfloor/read

# The build tag of the SSAS read floor's program as it is laid over the
# release the floor is measured against (scripts/ssas-runner/floor-build.sh):
# with it the program names no key that the release does not have. It changes
# that one program.
FLOOR_RELEASE_TAG = scoot_floor_release
FLOOR_READ = ./internal/tools/ssasfloor/read

# What gofmt reads: scoot's own files. The changed drivers in third_party/
# are other modules, which go vet and the lint pass by as well; the rebuild
# check holds them instead.
GOFMT_PATHS = $(wildcard *.go) $(filter-out third_party/,$(wildcard */))

## check: formatting, vet and lint
check: lint lint-workflows lint-shell
	@test -z "$$(gofmt -l $(GOFMT_PATHS))" || { echo "gofmt needed:"; gofmt -l $(GOFMT_PATHS); exit 1; }
	go vet ./...
	go vet -tags $(STAGE_POINTS_TAG) ./...
	go vet -tags $(READ_SPLIT_TAG) ./...
	go vet -tags $(FLOOR_RELEASE_TAG) $(FLOOR_READ)

## lint: golangci-lint at the pinned version, over the code built without a tag, with the stage points, and as the SSAS read floor's build that measures
lint: $(GOLANGCI_LINT)
	$(GOLANGCI_LINT) run ./...
	$(GOLANGCI_LINT) run --build-tags $(STAGE_POINTS_TAG) ./...
	$(GOLANGCI_LINT) run --build-tags $(READ_SPLIT_TAG) $(addsuffix /...,$(READ_SPLIT_PACKAGES))
	$(GOLANGCI_LINT) run --build-tags $(FLOOR_RELEASE_TAG) $(FLOOR_READ)/...

# The archive is checked against the pinned hash before anything is taken out
# of it, and the binary appears under its name only when whole.
$(GOLANGCI_LINT):
	@test -n "$(GOLANGCI_LINT_SHA256_$(GOLANGCI_LINT_PLATFORM))" \
	  || { echo "no golangci-lint hash for $(GOLANGCI_LINT_PLATFORM): add one to the Makefile"; exit 1; }
	@mkdir -p "$(@D)"
	curl -fsSL --retry 3 --retry-all-errors --retry-delay 5 -o "$@.tar.gz" \
	  "https://github.com/golangci/golangci-lint/releases/download/v$(GOLANGCI_LINT_VERSION)/$(GOLANGCI_LINT_ARCHIVE).tar.gz"
	@echo "$(GOLANGCI_LINT_SHA256_$(GOLANGCI_LINT_PLATFORM))  $@.tar.gz" | shasum -a 256 -c - >/dev/null \
	  || { echo "$(GOLANGCI_LINT_ARCHIVE).tar.gz does not have the hash the Makefile pins"; exit 1; }
	@tar -xzf "$@.tar.gz" -O "$(GOLANGCI_LINT_ARCHIVE)/golangci-lint" > "$@.part" && chmod +x "$@.part" && mv "$@.part" "$@"

# The workflow and shell lints `make check` runs, pinned and fetched as
# golangci-lint is: the archive is checked against the hash here before
# anything is taken out of it. To move to another version, change the version
# and the hash of each platform's archive together (actionlint's
# checksums.txt; shellcheck publishes none: take the hash of the downloaded
# archive).
ACTIONLINT_VERSION = 1.7.12
ACTIONLINT_SHA256_linux_amd64  = 8aca8db96f1b94770f1b0d72b6dddcb1ebb8123cb3712530b08cc387b349a3d8
ACTIONLINT_SHA256_linux_arm64  = 325e971b6ba9bfa504672e29be93c24981eeb1c07576d730e9f7c8805afff0c6
ACTIONLINT_SHA256_darwin_amd64 = 5b44c3bc2255115c9b69e30efc0fecdf498fdb63c5d58e17084fd5f16324c644
ACTIONLINT_SHA256_darwin_arm64 = aba9ced2dee8d27fecca3dc7feb1a7f9a52caefa1eb46f3271ea66b6e0e6953f
ACTIONLINT = $(CURDIR)/.cache/bin/actionlint-$(ACTIONLINT_VERSION)

SHELLCHECK_VERSION = 0.12.0
SHELLCHECK_SHA256_linux_amd64  = 28827970d4166f58329182a0593f506ea54b40e34f18414ff43392baff9dc754
SHELLCHECK_SHA256_linux_arm64  = ce1d8583a588c1065afc6808ee2d80746d463228323281e625300b3c5df35491
SHELLCHECK_SHA256_darwin_amd64 = 31b90f7479ff233e612e5a30b8120bd16194bc7453e9dfdbec40328ad791850a
SHELLCHECK_SHA256_darwin_arm64 = 4ea9ce683eb2a3350fb87940161b0c2c15e5d98dff3f410860401c9c9664c11a
# shellcheck names the platforms by uname -m.
SHELLCHECK_ARCH_linux_amd64  = linux.x86_64
SHELLCHECK_ARCH_linux_arm64  = linux.aarch64
SHELLCHECK_ARCH_darwin_amd64 = darwin.x86_64
SHELLCHECK_ARCH_darwin_arm64 = darwin.aarch64
SHELLCHECK = $(CURDIR)/.cache/bin/shellcheck-$(SHELLCHECK_VERSION)

# What they read: every workflow (actionlint does not read a composite action's action.yml: it takes it for a workflow), and every shell script
# the repository tracks (scripts/, scripts/agents/, the fixtures' scripts and
# the rest). Override either to lint something else; an empty list fails.
ACTIONLINT_PATHS ?= $(sort $(wildcard .github/workflows/*.yml .github/workflows/*.yaml))
SHELL_FILES      ?= $(shell git ls-files '*.sh' ':!:third_party')

## lint-workflows: actionlint at the pinned version over .github/workflows/
lint-workflows: $(ACTIONLINT)
	@test -n "$(strip $(ACTIONLINT_PATHS))" || { echo "lint-workflows: no workflow to lint"; exit 1; }
	$(ACTIONLINT) -shellcheck=$(SHELLCHECK) $(ACTIONLINT_PATHS)

## lint-shell: shellcheck at the pinned version over the repository's shell scripts
lint-shell: $(SHELLCHECK)
	@test -n "$(strip $(SHELL_FILES))" || { echo "lint-shell: no script to lint"; exit 1; }
	$(SHELLCHECK) -x -P SCRIPTDIR $(SHELL_FILES)

## test-lint: the lints fail on what they exist to catch
test-lint:
	scripts/lint_test.sh

$(ACTIONLINT):
	@test -n "$(ACTIONLINT_SHA256_$(GOLANGCI_LINT_PLATFORM))" \
	  || { echo "no actionlint hash for $(GOLANGCI_LINT_PLATFORM): add one to the Makefile"; exit 1; }
	@mkdir -p "$(@D)"
	curl -fsSL --retry 3 --retry-all-errors --retry-delay 5 -o "$@.tar.gz" \
	  "https://github.com/rhysd/actionlint/releases/download/v$(ACTIONLINT_VERSION)/actionlint_$(ACTIONLINT_VERSION)_$(GOLANGCI_LINT_PLATFORM).tar.gz"
	@echo "$(ACTIONLINT_SHA256_$(GOLANGCI_LINT_PLATFORM))  $@.tar.gz" | shasum -a 256 -c - >/dev/null \
	  || { echo "actionlint $(ACTIONLINT_VERSION) archive does not have the hash the Makefile pins"; exit 1; }
	@tar -xzf "$@.tar.gz" -O actionlint > "$@.part" && chmod +x "$@.part" && mv "$@.part" "$@"

$(SHELLCHECK):
	@test -n "$(SHELLCHECK_SHA256_$(GOLANGCI_LINT_PLATFORM))" \
	  || { echo "no shellcheck hash for $(GOLANGCI_LINT_PLATFORM): add one to the Makefile"; exit 1; }
	@mkdir -p "$(@D)"
	curl -fsSL --retry 3 --retry-all-errors --retry-delay 5 -o "$@.tar.xz" \
	  "https://github.com/koalaman/shellcheck/releases/download/v$(SHELLCHECK_VERSION)/shellcheck-v$(SHELLCHECK_VERSION).$(SHELLCHECK_ARCH_$(GOLANGCI_LINT_PLATFORM)).tar.xz"
	@echo "$(SHELLCHECK_SHA256_$(GOLANGCI_LINT_PLATFORM))  $@.tar.xz" | shasum -a 256 -c - >/dev/null \
	  || { echo "shellcheck $(SHELLCHECK_VERSION) archive does not have the hash the Makefile pins"; exit 1; }
	@tar -xJf "$@.tar.xz" -O shellcheck-v$(SHELLCHECK_VERSION)/shellcheck > "$@.part" && chmod +x "$@.part" && mv "$@.part" "$@"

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

## test: the Go tests; the tests that need a database skip themselves. Then the packages that the SSAS read floor's build that measures changes, built as it is
test:
	go test ./...
	go test -tags $(READ_SPLIT_TAG) $(READ_SPLIT_PACKAGES)
	go test -tags $(FLOOR_RELEASE_TAG) $(FLOOR_READ)

## databases: start the test databases and wait until each answers; DATABASE_SET=2 to 9 starts a set of its own, beside the shared one
# The first start of a set makes Oracle's database, which on a busy disk took
# just over five minutes; a start after that takes seconds.
databases: databases-fixtures databases-guard
	$(COMPOSE) up --detach --wait --wait-timeout 600

## databases-fixtures: put the fixtures the test databases mount in SCOOT_TEST_FIXTURES, outside the tree
databases-fixtures:
	scripts/databases-fixtures.sh $(if $(SCOOT_TEST_FIXTURES),'$(SCOOT_TEST_FIXTURES)')

# Refuses when that would recreate a container that is there; RECREATE=1 allows it.
databases-guard:
	@$(COMPOSE_ENV) RECREATE=$(RECREATE) scripts/databases-guard.sh docker compose -f compose.yaml

## databases-logs: save the test databases' logs, and whether one ran out of memory, in LOGS
LOGS ?= .cache/databases-logs
databases-logs:
	@$(COMPOSE_ENV) scripts/databases-logs.sh '$(LOGS)' docker compose -f compose.yaml

## test-databases: the services of compose.yaml are the same from every worktree
test-databases:
	scripts/databases_test.sh

## test-agents: the scripts that land agents' tickets, against a throwaway repository
test-agents:
	scripts/agents/land_test.sh
	scripts/agents/patch-scope_test.sh

## test-dev-servers: the script that points the harness at the dev servers and keeps their addresses out of a log, and the two scripts that run a SQL client on them, with made-up servers
test-dev-servers:
	scripts/dev-servers-harness_test.sh
	scripts/dev-servers-sql_test.sh

## test-cold-read: the cold read's two tools: the wrapper that gives a reader's docker run the dev servers and keeps their values out of what is printed, with made-up servers and a stand-in for docker; and the compose override that gives Airflow another DAGs folder
test-cold-read:
	scripts/dev-servers-docker-run_test.sh
	scripts/airflow-dags-folder_test.sh

## test-dataset: the script that makes the how-to guides' dataset, with made-up tables and stand-ins for the servers
test-dataset:
	scripts/adventure-works-dataset_test.sh

## test-documents-only: which changes the Pull request workflow takes for documents alone, against a throwaway repository
test-documents-only:
	scripts/documents-only_test.sh

## set-version: set a release's version in every page that holds it: make set-version TO=0.3.2
set-version:
	scripts/set-version.sh '$(TO)'

## test-set-version: the script behind set-version, against a throwaway repository with made-up pages, and a copy of the repository's own
test-set-version:
	scripts/set-version_test.sh

## databases-down: stop the test databases and delete their data
databases-down:
	$(COMPOSE) down --volumes

## database-codepage: start the opt-in Oracle whose character set is not UTF-8 and wait until it answers; its first start takes about two minutes
database-codepage:
	$(COMPOSE) --profile oracle-codepage up --detach --wait --wait-timeout 1800 oracle-codepage

## database-codepage-stop: stop the opt-in Oracle and keep its data
database-codepage-stop:
	$(COMPOSE) --profile oracle-codepage stop oracle-codepage

## database-codepage-down: remove the opt-in Oracle's container and delete its data, which on the shared set is the owner's to approve (docs/agents/oracle-codepage.md)
database-codepage-down:
	$(COMPOSE) --profile oracle-codepage down --volumes oracle-codepage

# The variables that point the tests at the databases of compose.yaml.
DATABASE_ENV = SCOOT_TEST_REQUIRE_DATABASES=1 \
	SCOOT_TEST_MSSQL_HOST=127.0.0.1 SCOOT_TEST_MSSQL_PORT=$(SCOOT_TEST_MSSQL_PORT) \
	SCOOT_TEST_MSSQL_USER=sa SCOOT_TEST_MSSQL_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' \
	SCOOT_TEST_MSSQL2017_HOST=127.0.0.1 SCOOT_TEST_MSSQL2017_PORT=$(SCOOT_TEST_MSSQL2017_PORT) \
	SCOOT_TEST_MSSQL2017_USER=sa SCOOT_TEST_MSSQL2017_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' \
	SCOOT_TEST_ORACLE_HOST=127.0.0.1 SCOOT_TEST_ORACLE_PORT=$(SCOOT_TEST_ORACLE_PORT) \
	SCOOT_TEST_ORACLE_TCPS_PORT=$(SCOOT_TEST_ORACLE_TCPS_PORT) \
	SCOOT_TEST_ORACLE_SERVICE=XEPDB1 SCOOT_TEST_ORACLE_USER=system SCOOT_TEST_ORACLE_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' \
	SCOOT_TEST_SFTP_HOST=127.0.0.1 SCOOT_TEST_SFTP_PORT=$(SCOOT_TEST_SFTP_PORT) SCOOT_TEST_SFTP_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' \
	SCOOT_TEST_FTP_HOST=127.0.0.1 SCOOT_TEST_FTP_PORT=$(SCOOT_TEST_FTP_PORT) SCOOT_TEST_FTP_IMPLICIT_PORT=$(SCOOT_TEST_FTP_IMPLICIT_PORT) \
	SCOOT_TEST_FTP_PLAIN_PORT=$(SCOOT_TEST_FTP_PLAIN_PORT) SCOOT_TEST_FTP_PASSWORD='$(SCOOT_TEST_DB_PASSWORD)' \
	$(if $(SCOOT_TEST_FIXTURES),SCOOT_TEST_FIXTURES='$(SCOOT_TEST_FIXTURES)')
# The S3-compatible store of compose.yaml, over HTTP and over HTTPS.
DATABASE_ENV += SCOOT_TEST_S3_HOST=127.0.0.1 SCOOT_TEST_S3_PORT=$(SCOOT_TEST_S3_PORT) SCOOT_TEST_S3_TLS_PORT=$(SCOOT_TEST_S3_TLS_PORT) \
	SCOOT_TEST_S3_SECRET='$(SCOOT_TEST_DB_PASSWORD)'

# The race detector slows scoot's own code several times over, and the
# largest package runs for minutes without it: go test's ten minutes for one
# package is not enough on a slow machine.
RACE_TIMEOUT ?= 30m

# The crash-safety tests, in a build with the stage points in it.
CRASH_TESTS = $(DATABASE_ENV) go test -count=1 -tags $(STAGE_POINTS_TAG) -run '^TestCrash' ./internal/engine/local/

## test-integration: every Go test against the test databases, then the crash-safety tests; a database that is missing fails
test-integration: databases
	$(DATABASE_ENV) go test -count=1 ./...
	$(CRASH_TESTS)

## test-race: every Go test against the test databases, under the race detector
test-race: databases
	$(DATABASE_ENV) go test -race -count=1 -timeout $(RACE_TIMEOUT) ./...

## test-crash: only the crash-safety tests, which kill a run at each stage point
test-crash: databases
	$(CRASH_TESTS)

## test-one: the tests of one package that a pattern names, against the test databases: make test-one RUN='^TestName$$' PKG=./internal/mssql
test-one: test-one-usage databases
	$(DATABASE_ENV) go test -count=1 -run '$(value RUN)' $(PKG)

## test-oracle-floor: the Oracle read floor, scoot's read beside the oracle_scanner extension's on three tables (docs/maintainers/benchmarks.md); ROWS is the fact table's rows, 5000000 for the spec's sizes: make test-oracle-floor ROWS=500000
ROWS ?= 5000000
test-oracle-floor: databases
	$(DATABASE_ENV) SCOOT_ORACLE_FLOOR_ROWS=$(ROWS) go test -count=1 -v -timeout 40m -run '^TestOracleReadFloor$$' ./internal/oracle

## test-mssql-write-floor: the SQL Server write floor, scoot's load beside the mssql extension's on three tables at 1, 4 and 8 connections (docs/maintainers/benchmarks.md); ROWS is the fact table's rows, 5000000 for the spec's sizes: make test-mssql-write-floor ROWS=500000
test-mssql-write-floor: databases
	$(DATABASE_ENV) SCOOT_MSSQL_FLOOR_ROWS=$(ROWS) go test -count=1 -v -timeout 55m -run '^TestSQLServerWriteFloor$$' ./internal/mssql

## test-csv-read-floor: the CSV read floor, scoot's read of a generated file beside DuckDB's own typed read of it (docs/maintainers/benchmarks.md); it needs no database. ROWS is the file's rows, 3000000 for the spec's size: make test-csv-read-floor ROWS=300000
test-csv-read-floor: ROWS = 3000000
test-csv-read-floor:
	SCOOT_CSV_FLOOR_ROWS=$(ROWS) go test -count=1 -v -timeout 15m -run '^TestCSVReadFloor$$' ./internal/fileread

## test-excel-read-floor: the Excel read floor, a pipeline's extract stage over the generated ledger, a workbook of 30 columns (docs/maintainers/benchmarks.md); it needs no database. ROWS is the ledger's rows, 400000 for the design size, the only one the floor is held for: make test-excel-read-floor ROWS=20000. The ledger, about 200 MB with its expected table, stays in .cache/excel-read-floor, where the next run writes over it
EXCEL_FLOOR_LEDGER = $(CURDIR)/.cache/excel-read-floor
test-excel-read-floor: ROWS = 400000
test-excel-read-floor:
	cd internal/fileread/testdata/messy-workbooks && go run . -large -rows $(ROWS) -out '$(EXCEL_FLOOR_LEDGER)'
	SCOOT_EXCEL_FLOOR_LEDGER='$(EXCEL_FLOOR_LEDGER)' SCOOT_EXCEL_FLOOR_ROWS=$(ROWS) go test -count=1 -v -timeout 15m -run '^TestExcelReadFloor$$' ./internal/extract

## test-ssas-floor: the SSAS read floor, four MDX statements through this build and through the 0.3.2 release, each of them again under each response encoding and beside a playback of the server's reply, for the headroom, and the lines reported beside them (docs/maintainers/benchmarks.md), on a runner that scripts/ssas-runner/ set up. MODE is the server mode, tabular or multidimensional, PART one of its two parts alone, floor or reported, and STATEMENT one line alone, by its name in the summary: make test-ssas-floor MODE=tabular STATEMENT='dense at 100 Mbit/s'. Both builds are made first, into .cache/ssas-read-floor, and the .NET driver's program. floor.sh takes STATEMENT from the environment, where make puts it, and no recipe may paste it: in the workflow it is free text
test-ssas-floor:
	scripts/ssas-runner/floor.sh '$(MODE)' '$(PART)'

## measure-run-record: what the run record's queries and its migration take on a large run record (docs/maintainers/run-record-indexes.md); RUNS is the runs it holds and MEASURE one of the two, Queries or Migration: make measure-run-record RUNS=300000 MEASURE=Migration
RUNS    ?= 100000
MEASURE ?= Queries|Migration
measure-run-record: databases
	$(DATABASE_ENV) SCOOT_MEASURE_RUNS=$(RUNS) go test -count=1 -v -timeout 60m -run '^TestMeasureThe.*($(MEASURE))' ./internal/state

## measure-merge: what a merge takes on a large target, beside full, and what an index at the source is worth (docs/maintainers/merge-on-a-large-target.md); ROWS is the rows of the target, ROUNDS how often each case is timed after a first time that is not counted, 0 for that first time alone, CHANGED the percentages of the rows that a merge reads, of 0.1, 1, 10 and 100, by default all, and MEASURE one of IntoATarget, BesideFull, KeepingTheNewest, ReadOfASQLServerSource, ReadOfAnOracleSource, UnderASweep, RereadBesideASweep, SourceOfASweepOnSQLServer, SourceOfASweepOnOracle, KeyTableOfASweep and LogOfASweep, and CASES a regular expression for the cases of UnderASweep by name: make measure-merge ROWS=10000000 ROUNDS=5 MEASURE=IntoATarget. The published figures need SCOOT_TEST_MSSQL_MEMORY_MB=16384 and DATABASE_SET=2, a set of databases of its own
ROUNDS ?= 1
CHANGED ?=
CASES ?=
# How long one measurement may go on before it stops by itself.
MEASURE_LIMIT ?= 12h
measure-merge: ROWS = 100000
measure-merge: MEASURE = IntoATarget/plain,_scattered
measure-merge: databases
	$(DATABASE_ENV) SCOOT_MEASURE_MERGE_ROWS=$(ROWS) SCOOT_MEASURE_MERGE_ROUNDS=$(ROUNDS) SCOOT_MEASURE_MERGE_CHANGED='$(CHANGED)' SCOOT_MEASURE_SWEEP_CASES='$(CASES)' go test -count=1 -v -timeout $(MEASURE_LIMIT) -run '^TestMeasureMerge.*$(MEASURE)' ./internal/engine/local

## measure-sweep: the small trial of a sweep: what each part of it takes as the table grows, three rounds at each of the sizes ROWS, each size and kind of key a measurement of its own that stops by itself after 30 minutes (docs/maintainers/merge-on-a-large-target.md): SCOOT_TEST_MSSQL_MEMORY_MB=16384 make measure-sweep DATABASE_SET=2
measure-sweep: ROWS = 150000 500000 1000000
measure-sweep: ROUNDS = 3
measure-sweep: MEASURE_LIMIT = 30m
measure-sweep: CASES = ^(an ordinary run|nothing missing|1% missing together|1% changed together|1% missing scattered)$$
measure-sweep: databases
	@set -e; for rows in $(ROWS); do for key in order_id order_code; do \
	  $(MAKE) --no-print-directory measure-merge ROWS=$$rows ROUNDS=$(ROUNDS) MEASURE_LIMIT=$(MEASURE_LIMIT) CASES='$(CASES)' MEASURE="UnderASweep/$$key/(heap|index_on_the_key)"; \
	done; done

## measure-sweep-large: a sweep of ten million rows, part by part: every target and amount missing, rereads and `full` beside it, what it asks of a SQL Server and an Oracle source, its key table and its log (docs/maintainers/merge-on-a-large-target.md). It takes hours, stops by itself after LARGE_MINUTES and says how far it is in LARGE_STATUS; SHORT=1 is the two targets furthest apart and the cases that decide most: SCOOT_TEST_MSSQL_MEMORY_MB=16384 make measure-sweep-large DATABASE_SET=2
SHORT ?=
measure-sweep-large: ROWS = 10000000
measure-sweep-large: ROUNDS = 3
ifeq ($(SHORT),)
LARGE_MINUTES ?= 1440
measure-sweep-large: CASES =
# The two targets furthest apart come first, and the longest parts last.
LARGE_PARTS ?= UnderASweep/order_id/heap UnderASweep/order_code/index_on_the_key SourceOfASweepOnSQLServer SourceOfASweepOnOracle KeyTableOfASweep LogOfASweep BesideFull \
  UnderASweep/order_id/index UnderASweep/order_code/(heap|index_on_the_date) RereadBesideASweep
else
LARGE_MINUTES ?= 180
measure-sweep-large: CASES = ^(an ordinary run|nothing missing|1% missing together|1% missing scattered|1% missing together, a merge of the same rows)$$
LARGE_PARTS ?= UnderASweep/order_id/heap UnderASweep/order_code/index_on_the_key
endif
# A part that fails or runs out of time leaves the others to run, while there
# is time, and the whole fails at its end.
# One line that says how far it is, for whoever waits for it: read the file,
# not the log.
LARGE_STATUS ?= .cache/measure-sweep-large.status
measure-sweep-large: databases
	@end=$$(( $$(date +%s) + $(LARGE_MINUTES) * 60 )); failed=; i=0; \
	n=$(words $(LARGE_PARTS)); mkdir -p "$$(dirname '$(LARGE_STATUS)')"; \
	for part in $(foreach part,$(LARGE_PARTS),'$(part)'); do \
	  i=$$((i+1)); left=$$(( (end - $$(date +%s)) / 60 )); \
	  if [ $$left -lt 10 ]; then failed="$$failed $$part (no time left)"; continue; fi; \
	  echo "$$(date '+%F %T'): $$part, with $$left minutes left"; \
	  echo "$$(date '+%F %T'): part $$i of $$n, $$part, is running; it stops by itself in $$left minutes; not measured whole so far:$${failed:- none}" >'$(LARGE_STATUS)'; \
	  $(MAKE) --no-print-directory measure-merge ROWS=$(ROWS) ROUNDS=$(ROUNDS) MEASURE_LIMIT=$${left}m CASES='$(CASES)' MEASURE="$$part" || failed="$$failed $$part"; \
	done; \
	echo "$$(date '+%F %T'): ended"; \
	echo "$$(date '+%F %T'): ended after $$n parts; not measured whole:$${failed:- none}" >'$(LARGE_STATUS)'; \
	[ -z "$$failed" ] || { echo "not measured whole:$$failed"; exit 1; }

## measure-sweep-far: a sweep whose source is on another server than its target, beside an ordinary run, a reread and `full`, from SQL Server and from Oracle, with narrow rows and wide ones: against the test databases, to try the harness (docs/maintainers/merge-on-a-large-target.md). PARTS is a `go test -run` pattern for the parts, such as mssql/wide, and CASES one for the cases
PARTS ?= .*
WIDE_ROWS ?= $(ROWS)
ORACLE_WIDE_ROWS ?= $(WIDE_ROWS)
FAR_TEST = SCOOT_MEASURE_MERGE_ROWS=$(ROWS) SCOOT_MEASURE_WIDE_ROWS=$(WIDE_ROWS) SCOOT_MEASURE_ORACLE_WIDE_ROWS=$(ORACLE_WIDE_ROWS) \
	SCOOT_MEASURE_MERGE_ROUNDS=$(ROUNDS) SCOOT_MEASURE_SWEEP_CASES='$(CASES)' \
	go test -count=1 -v -timeout $(MEASURE_LIMIT) -run '^TestMeasureSweepFromAnotherServer$$/$(PARTS)' ./internal/engine/local
measure-sweep-far: ROWS = 20000
measure-sweep-far: MEASURE_LIMIT = 30m
measure-sweep-far: databases
	$(DATABASE_ENV) $(FAR_TEST)

## measure-sweep-dev-servers: the same against the dev servers on Azure, which must be running (docs/agents/dev-servers.md): it reads where they are from DEV_SERVERS_ENV, prints none of it, and stops by itself after MEASURE_LIMIT: make measure-sweep-dev-servers ROWS=10000000 ORACLE_WIDE_ROWS=5000000 ROUNDS=3 MEASURE_LIMIT=6h
DEV_SERVERS_ENV ?= $(HOME)/dev-servers/connection.env
measure-sweep-dev-servers: ROWS = 1000000
measure-sweep-dev-servers: MEASURE_LIMIT = 30m
measure-sweep-dev-servers:
	@DEV_SERVERS_ENV='$(DEV_SERVERS_ENV)' scripts/dev-servers-harness.sh env $(FAR_TEST)

## measure-oracle-fetch: what a read of Oracle takes as Oracle sends more rows at a time (docs/maintainers/oracle-rows-a-fetch.md), against the Oracle of the test databases, which is close by. FETCH_SIZES are the numbers of rows a fetch, and PARTS a `go test -run` pattern for the reads: keys, narrow, wide, lobs, floor-fact, floor-wide and floor-dates: make measure-oracle-fetch ROWS=1000000 ROUNDS=5
FETCH_SIZES ?= 1000 2500 5000 10000 25000 65535
FETCH_WIDE_ROWS ?= 300000
FETCH_TEST = SCOOT_MEASURE_FETCH_ROWS=$(ROWS) SCOOT_MEASURE_FETCH_WIDE_ROWS=$(FETCH_WIDE_ROWS) SCOOT_MEASURE_FETCH_SIZES='$(FETCH_SIZES)' SCOOT_MEASURE_FETCH_ROUNDS=$(ROUNDS) \
	go test -count=1 -v -timeout $(MEASURE_LIMIT) -run '^TestMeasureRowsAFetch$$/$(PARTS)' ./internal/oracle
measure-oracle-fetch measure-oracle-fetch-dev-servers: ROWS = 1000000
measure-oracle-fetch measure-oracle-fetch-dev-servers: ROUNDS = 3
measure-oracle-fetch measure-oracle-fetch-dev-servers: MEASURE_LIMIT = 30m
measure-oracle-fetch: databases
	$(DATABASE_ENV) $(FETCH_TEST)

## measure-oracle-fetch-dev-servers: the same against the Oracle dev server on Azure, which must be running (docs/agents/dev-servers.md): the orders alone, and not the tables of the read floor. The other two servers may be off. It prints no address, and stops by itself after MEASURE_LIMIT
measure-oracle-fetch-dev-servers: PARTS = ^(keys|narrow|wide|lobs)$$
# Without the SQL Servers' passwords the harness asks for neither of them.
measure-oracle-fetch-dev-servers:
	@DEV_SERVERS_ENV='$(DEV_SERVERS_ENV)' scripts/dev-servers-harness.sh \
	  env -u SCOOT_TEST_REQUIRE_DATABASES -u SCOOT_TEST_MSSQL_PASSWORD -u SCOOT_TEST_MSSQL2017_PASSWORD $(FETCH_TEST)

## test-one-codepage: as test-one, with the Oracle tests reading the opt-in Oracle whose character set is not UTF-8
test-one-codepage: test-one-usage databases database-codepage
	$(DATABASE_ENV) SCOOT_TEST_ORACLE_PORT=$(SCOOT_TEST_ORACLE_CODEPAGE_PORT) SCOOT_TEST_ORACLE_SERVICE=FREEPDB1 SCOOT_TEST_ORACLE_TCPS_PORT= go test -count=1 -run '$(value RUN)' $(PKG)

## save-records: save the records of a published release, made by its own scoot (docs/maintainers/releasing.md): make save-records RELEASE=1.2.3
save-records:
	@test -n "$(RELEASE)" || { echo "usage: make save-records RELEASE=<version>"; exit 2; }
	$(MAKE) databases
	$(DATABASE_ENV) scripts/save-records.sh '$(RELEASE)'

test-one-usage:
	@test -n '$(value RUN)' && test -n "$(PKG)" \
	  || { echo "usage: make test-one RUN='<pattern>' PKG=./internal/<package>"; exit 2; }

## image: build the image locally, as CI does
image:
	scripts/build-image.sh "$(IMAGE):$(TAG)" "$(VERSION)"

## test-image: build the image and run the tests that drive it, against the test databases
test-image: image databases
	$(DATABASE_ENV) SCOOT_IMAGE="$(IMAGE):$(TAG)" SCOOT_IMAGE_VERSION="$(VERSION)" go test -count=1 -run '^TestImage' ./cmd/scoot/

## test-upgrade: an image that is there, upgrading what the last published release loaded, against the test databases; needs gh logged in: make test-upgrade VERSION=1.2.3
test-upgrade: databases
	$(DATABASE_ENV) SCOOT_IMAGE="$(IMAGE):$(TAG)" go test -count=1 -v -run '^TestUpgradeFromTheLastRelease$$' ./cmd/scoot/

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

## test-ssas-dropped: runs from the SSAS test VM into the test SQL Server: one whose socket is cut, and which recovers, and merges that load and load again
test-ssas-dropped: databases
	@$(DATABASE_ENV) $(SSAS_VM) go test -count=1 -v -timeout 30m -run '^TestVM' ./internal/engine/local

## test-xmla-documents: the committed cases of Microsoft's documents (internal/xmla/testdata/documents) are what the harness's program (harness/ssas-documents) makes, and the program's own tests, after the script's own test; it needs no server
test-xmla-documents:
	scripts/ssas-documents_test.sh
	scripts/ssas-documents.sh

# PARITY is what follows the harness's query set: -timed, -profile FILE or
# -verdict (_parity/README.md).
PARITY ?=

## test-ssas-parity: the parity harness, the fork and scoot compared over the fixed query set, against the SSAS test VM: make test-ssas-parity PARITY=-timed
test-ssas-parity:
	cd _parity && ../$(SSAS_VM) --file-variables go run . -queries queries $(PARITY)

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

## proof-workbooks: the proof of the Excel format reader outside the pull-request suite (ADR 0027): the public workbooks, fetched against their checksums into WORKBOOKS, a folder outside the repo, and compared cell by cell with an independent parser. It needs the network and python3: make proof-workbooks WORKBOOKS=~/.cache/scoot-workbooks
proof-workbooks:
	@test -n "$(WORKBOOKS)" || { echo "usage: make proof-workbooks WORKBOOKS=<a folder outside the repo>"; exit 2; }
	scripts/workbook-proof.sh "$(WORKBOOKS)"
