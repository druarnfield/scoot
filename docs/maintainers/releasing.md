# Releasing scoot

For release maintainers. The decisions behind this are in the step 1 spec, section 16 (`docs/specs/step-1-engine-cli.md`), and in ADRs 0013, "The Linux binary is built on Enterprise Linux 9", 0014, "The load is written by scoot's own bulk encoder on a fork of go-mssqldb", 0015, "Rows read in Go reach DuckDB through one table function", and 0016, "A table pipeline is still read through a generated query". Scoot loads no DuckDB extension, so a release has none to install, pin or attach.

## What is pinned where

| Piece | Pinned by |
|---|---|
| DuckDB | The `github.com/duckdb/duckdb-go/v2` line in `go.mod`, and nowhere else. The driver's minor version is the DuckDB version: `v2.20001.0` is DuckDB 2.0.1 |
| The Linux builder and the runtime base | The two `FROM` lines in `Dockerfile`, by digest: AlmaLinux 9 and distroless |
| Go, for both binaries | `GO_VERSION` and `GO_SHA256` in `Dockerfile`: the version, and the hash of its Linux archive. The Windows build takes the version from there |
| The Linux binary's GCC | Not pinned: the builder image has none, and it is installed from AlmaLinux 9's repositories. The build fails unless it is GCC 11 |
| The Windows binary's GCC | Not pinned: it is the `windows-2025` runner's. The release notes name it |
| go-ora | `third_party/go-ora/`: go-ora v3 at master commit `827975e` (`v3.0.2-0.20261219212846-827975e1f242` at the Go proxy) with scoot's eight changes, named in `go.mod` by a `replace`. `third_party/go-ora.manifest` names the version and its `h1:` hash. It moves by hand: [The changed drivers](#the-changed-drivers) |
| go-mssqldb | `third_party/go-mssqldb/`: go-mssqldb v1.12.0 with scoot's five changes, named in `go.mod` by a `replace`. `third_party/go-mssqldb.manifest` names the version and its `h1:` hash. It moves by hand: [The changed drivers](#the-changed-drivers) |

A test (`internal/pins_test.go`) fails if anything a build reads names the DuckDB version a second time. It skips the folder `harness/`, whose module imports nothing of scoot's and so cannot pin DuckDB: a number there can hold the version's digits by chance.

## Licence texts

`make licences` writes `.cache/THIRD_PARTY_LICENCES.txt`: the licence and notice files of every module linked into scoot, of both changed drivers in `third_party/`, and of Go's standard library. It is generated and never committed. `LICENCES_GOOS=windows` writes the file for `scoot.exe`, and `LICENCES=<file>` names another path. It fails, naming the module, if a linked module has no `LICENSE` or `COPYING` file at its top. Scoot's own `LICENSE` and `NOTICE` are left out of it, since each release carries them beside it; what is ported into scoot's tree, `internal/xmla/`, is in it.

The image build runs the same program and carries the file at `/opt/scoot/THIRD_PARTY_LICENCES.txt`; the Linux archive carries that file, and the Windows archive the one made beside `scoot.exe`. It reads module trees only: what DuckDB compiles into its static library is not listed beyond its own modules' files.

## What a release is

One image and two binaries, linux-amd64 and windows-amd64, from one commit:

| Published | Where | Holds |
|---|---|---|
| The image | `ghcr.io/druarnfield/scoot:1.2.3`, that tag alone. There is no `latest` | The Linux binary, and in `/opt/scoot/` `LICENSE`, `NOTICE` and its licence texts |
| `scoot-1.2.3-linux-amd64.tar.gz` | The GitHub release `v1.2.3` | `scoot`, `LICENSE`, `NOTICE`, `internal/xmla/LICENSE`, `internal/xmla/ATTRIBUTION.md`, `THIRD_PARTY_LICENCES.txt` |
| `scoot-1.2.3-windows-amd64.zip` | the same | `scoot.exe` and the same five |
| `SHA256SUMS` | the same | The SHA-256 of both archives |

The Linux binary is built once, in the `Dockerfile`, on Enterprise Linux 9 (ADR 0013). The archive's file is taken out of the image, so the two are one file and the image tests cover it. `LICENSE` and `NOTICE` are the repo root's: scoot's own code is under the Apache License 2.0, and `NOTICE` holds its copyright line and the port's attribution. `internal/xmla/LICENSE` and `internal/xmla/ATTRIBUTION.md` are the licence and attribution of the client ported from the xmla extension, kept under their path in the repo so that neither `LICENSE` overwrites the other. Nothing is signed.

## The version

It is semver, and the git tag is it with a `v` in front.

- A new DuckDB, a moved go-ora or a new go-mssqldb is a **minor** release, after the full suite and the hand-run dev-server suite. Dependabot leaves those three alone; they move by hand, one at a time.
- A new builder or runtime base, a Go patch or any other module is a **patch** release.

The number does not choose the procedure: [a patch release](#a-patch-release) is cut by a shorter one only when it meets the conditions there. A new builder base or a Go patch changes the build, and so takes the full one.

A release sets the version in the pages that hold it, in the commit that is tagged, and `make set-version TO=X.Y.Z` makes the edit. It runs `scripts/set-version.sh`, which moves every place listed below from the version the tutorial's project file has to the one you give, and prints the files it changed. It also sets the version in the one line of `internal/user_docs_install_upgrade_airflow_test.go` that names the image of the Airflow page. It leaves history as it is: this page, [what is tested](../reference/what-is-tested.md), the specs and the saved records.

**When a page holds the old version in a form the script does not know,** it names the file and the line and writes nothing. Add the form to the script, with a case in `scripts/set-version_test.sh`, or reword the page. It reads `README.md`, `docs/README.md`, the four folders of user pages and `infra/airflow/`, so it reads a new page that no list here names yet. `make test-set-version`, which every pull request runs, sets a version in a copy of the repository's own pages, so a page in such a form fails there and not on the day of the release.

It does not take out the lines that say a version isn't released yet, which is done by hand. One that names the version being moved from is a form the script does not know: take it out first.

[The tutorial](../tutorials/load-your-first-csv-file.md) runs scoot from the image of one version, and it has that version in three places:

- the image tag in step 4 of the page, `ghcr.io/druarnfield/scoot:X.Y.Z`;
- the line `scoot X.Y.Z` that the page shows `scoot --version` printing;
- `engine:` in `docs/tutorials/first-csv-file/scoot_project.yaml`, and in the copy of that file on the page.

`TestTutorialPageProjectAndImageAreOneVersion` holds the three to each other, and nothing holds them to the release: a tutorial left at an older version passes every test. The same commit removes the line near the top of the page that says its version isn't released yet.

The how-to pages hold the version too, and the same commit sets it there:

- [Install scoot](../how-to/install-scoot.md): the image tag, the names of the archive and of the saved image, `engine:` in its project file, and what it shows `doctor` and `scoot --version` printing. The line near its top that says the version isn't released yet goes;
- [Upgrade scoot](../how-to/upgrade-scoot.md): the version it moves to, in its text, its image tags, its project file and the messages it shows. The version it moves from, 0.1.0, stays;
- [Call scoot from Airflow](../how-to/call-scoot-from-airflow.md): `engine:` in its project file and `IMAGE` in its DAG, and the same two in `infra/airflow/`, which a test holds to the page;
- [Connect to a SQL Server whose certificate is refused](../how-to/connect-to-a-sql-server-whose-certificate-is-refused.md): `engine:` in its project file and its image tag;
- [Log in to SQL Server with Windows authentication](../how-to/log-in-to-sql-server-with-windows-authentication.md): `engine:` in its project file.

**Install scoot runs `init` through the image, and the tag there must be of the first release that has `init`, or of a later one.** Release 0.3.0 has no `init`, and 0.3.1 is the first that does: the line was run before its tag, with an image built from that commit.

`TestHowToPagesAreAtTheTutorialsVersion` holds every image tag and every `engine:` of those pages to the tutorial's version, but for 0.1.0. It does not read the archive names or the shown output: the script sets those.

Four reference pages hold the version too, and the same commit sets it there:

- [scoot init](../reference/scoot-init.md): `engine:` in the project file it shows, and the version in that file's link, which is to the files of the release. `TestTheInitPageShowsWhatInitWritesAndPrints` holds the two to each other;
- [The variables scoot reads](../reference/variables.md): `engine:` in its example;
- [The project file](../reference/project-file.md): `engine:` in its example;
- [scoot doctor](../reference/scoot-doctor.md): the engine's version in the JSON document it shows.

`TestTheReleasePageNamesEveryPageThatHoldsTheVersion` fails when a page holds the tutorial's version in one of these forms and neither list has it.

Two acts of the install page can't be run with the tag the page names until that tag is published: `docker pull`, and `docker load` answering `Loaded image:` with that name. Run both once the image is published, and correct the page's row of [what is tested](../reference/what-is-tested.md#the-how-to-pages).

## The pages run again by hand

No test holds a how-to page to a server it was written against, and none holds a page to a reader who has only the page. Before each release both are done again by hand, on the commit that will be tagged. Each is a proof and not a test: record in the release's pull request what was run and what was corrected.

**The how-to pages that read a server** are followed again in full, against the dev servers (`docs/agents/dev-servers.md`), the SSAS VM (`docs/agents/ssas-vm.md`) and the dev machine's Airflow (`docs/agents/airflow.md`), with the dataset that `scripts/adventure-works-dataset.sh` makes ([the dataset](the-dataset.md)). Starting a server needs the owner's yes. They are the pages whose row of [what is tested](../reference/what-is-tested.md#the-how-to-pages) names a server:

- [Install scoot](../how-to/install-scoot.md)
- [Connect to a SQL Server whose certificate is refused](../how-to/connect-to-a-sql-server-whose-certificate-is-refused.md), whose steps that need a CA are run on the dev machine's containers, since the dev servers present certificates SQL Server made for itself
- [Connect to Oracle over TCPS](../how-to/connect-to-oracle-over-tcps.md), whose TCPS steps are run on the dev machine's container Oracle, since `oracle` has no TCPS address
- [Load only changed rows](../how-to/load-only-changed-rows.md)
- [Find and load the rows a merge missed](../how-to/find-and-load-the-rows-a-merge-missed.md)
- [Recover from a failed or interrupted run](../how-to/recover-from-a-failed-run.md)
- [Find out why a pipeline began to fail](../how-to/find-out-why-a-pipeline-began-to-fail.md)
- [Repair a collation changed by hand](../how-to/repair-a-collation-changed-by-hand.md)
- [Read an SSAS model in chunks](../how-to/read-an-ssas-model-in-chunks.md)
- [Upgrade scoot](../how-to/upgrade-scoot.md)
- [Call scoot from Airflow](../how-to/call-scoot-from-airflow.md)

A page that no longer holds is corrected, with the output it shows, and its row of what is tested gets the new date and what was run. `TestTheReleasePageNamesTheHowToPagesRunAgainByHand` fails when a row names a server and this list lacks its page.

**The five pages whose row names the dev machine's containers alone** are not in that list. Three are read cold, below. The other two, [Load an encrypted workbook](../how-to/load-an-encrypted-workbook.md) and [Read data files from SFTP, FTP or S3](../how-to/read-data-files-from-sftp-ftp-or-s3.md), are followed again on the dev machine's containers (`make databases`), with the dataset's files: no test and no reader runs them.

**One page is followed on neither**: [Log in to SQL Server with Windows authentication](../how-to/log-in-to-sql-server-with-windows-authentication.md) needs a Windows machine, and an account of it with a login on a SQL Server. No dev server and no container can log in so. The Windows job runs its keys and reads its two `doctor` lines for every change but one to documents alone, and for every release (`cmd/scoot/exe_authentication_windows_test.go`), with a local account. If a Windows machine in a domain turns up, follow the page there before the tag and change [its row](../reference/what-is-tested.md#the-how-to-pages).

**The cold read** is a reader who has never seen the repository following seven pages from the docs alone: [how a cold read is done](the-cold-read.md). Whatever the reader had to guess is corrected on the page, and a new reader reads the corrected page again.

- On containers alone: [the tutorial](../tutorials/load-your-first-csv-file.md), [Load a folder of CSV files, each once](../how-to/load-a-folder-of-csv-files-each-once.md), [Load a workbook](../how-to/load-a-workbook.md) and [Get past a broken or changed data file](../how-to/get-past-a-broken-or-changed-data-file.md).
- With the dev servers standing in for the reader's own: [Connect to Oracle over TCPS](../how-to/connect-to-oracle-over-tcps.md), [Load only changed rows](../how-to/load-only-changed-rows.md) and [Call scoot from Airflow](../how-to/call-scoot-from-airflow.md).

## A patch release

A patch release is one that moves the third number, such as 0.3.1 to 0.3.2: bug fixes, test fixes and small additions. It is cut by a shorter procedure, by the owner's ruling of 1 January 2027: the full one took more of a release of a few fixes than the fixes did.

**A release may take the shorter procedure only when all of these hold.** Otherwise it takes the full one, whatever its number:

- it holds no migration;
- it moves none of DuckDB, go-ora and go-mssqldb;
- it changes nothing in the build or in the `Release` workflow;
- it brings no new strategy and no new source kind.

So a patch release has no migration to close and needs no rehearsal.

| Step of the full procedure | In a patch release |
|---|---|
| [The version](#the-version) set in every page that holds it | Kept |
| The how-to pages that read a server, followed again | Only the pages its tickets name |
| The cold read of seven pages | Left out, but for a page of the seven that the release rewrote: one whose numbered steps, commands or what the reader must have changed. A page changed in its notes alone is followed, not read cold |
| The hand-run dev-server suite | Kept: CI never runs it |
| All that the `Release` workflow does, the upgrade test among it | Kept |
| `docker pull` and `docker load` of the install page, once the image is out | Kept |
| [Saving the release's records](#saving-a-releases-records) | Left out, unless a ticket changed what scoot writes into its records |
| The audits of the run that built it (`docs/agents/parallel-runs.md`) | One code review of the integration branch in their place |

**Each ticket of a patch release has a line `Pages to follow again`,** written when the ticket is triaged: the how-to pages it touches, or "none". A ticket touches a page when it changes the page, or changes what scoot does or prints in a step the page shows. The release follows the pages its tickets name, once each, as [the pages run again by hand](#the-pages-run-again-by-hand) says, and no others.

**A how-to page that is new in the release** is followed once and read cold once before the tag, whichever procedure the release takes: no reader has followed it yet.

**A ticket that changes what scoot writes into its records** without a migration says so, and the release then saves its records as any other does. Without such a ticket a patch release leaves what the release before it left, and the records of that one stand for both.

**The release's pull request records** the pages that were followed and what was corrected, how the dev-server suite ended, and in one line the steps left out under this section.

## Cutting a release

For [a patch release](#a-patch-release), step 2 is the pages its tickets name, and steps 4, 5, 8 and 9 fall away.

1. Pick the version, by the rules above, and [set it in the pages](#the-version): `make set-version TO=X.Y.Z`.
2. Run the how-to pages that read a server again, and do the cold read again: [the pages run again by hand](#the-pages-run-again-by-hand).
3. Run the hand-run dev-server suite (spec, "Testing Decisions"): `scripts/dev-servers-harness.sh go test -count=1 -timeout 120m ./...`. Without the timeout Go ends a package after ten minutes, which cut `internal/engine/local` short at 0.3.2. CI does not run it. No pipeline has been run from the Windows binary against the dev servers, and [what is tested](../reference/what-is-tested.md#the-windows-binary) says its Oracle read is untested on Windows: if a Windows machine that reaches them turns up, run one pipeline from Oracle and one from SQL Server there before the tag, and change that sentence.
4. **Close the migration**, if this is the first release to hold one: [its checksum is recorded](#closing-a-migration) before the tag, and [the text for its release notes](#what-the-release-notes-say-of-a-migration) is ready.
5. If the workflow or the build has changed since the last release, or a migration is new in this one, make a rehearsal first ([below](#a-rehearsal)).
6. Tag the commit on `main` and push the tag:

   ```sh
   git tag v1.2.3
   git push origin v1.2.3
   ```

7. The `Release` workflow (`.github/workflows/release.yml`) then runs four jobs:
   - **Linux binary and image**: the rebuild check of `third_party/` (`make third-party`, the pull request's **Changed drivers**), the checks, the Go tests that need no database, the image build and the image tests. Those take the binary out of the image as the archive does and start it on CentOS Stream 9 and Ubuntu 22.04. Last comes [the upgrade test](#the-upgrade-test).
   - **Windows binary**: the pull request's Windows job, with the version stamped in: the build, the Go tests that need no database, and whole pipelines through that `scoot.exe`.
   - **Archives**: both archives, from the tested image and the tested `scoot.exe`.
   - **Publish**, only when the other three have passed: it pushes the image, then makes the GitHub release as a draft, uploads both archives and `SHA256SUMS`, and makes it visible.

8. Once it is published, and it is the first release to hold a migration, add [the text about it](#what-the-release-notes-say-of-a-migration) to its notes at once.
9. Save its records ([below](#saving-a-releases-records)), before another migration is written.

A release is complete only when the image and both archives are there. Look at the first one made by a changed workflow: the notes open with the GCC of `scoot.exe`.

**Nothing is published twice.** If a run fails half way, run it again ("Re-run failed jobs", or all of them): it adds what is missing and replaces nothing.

- An image that is on GHCR stays, and the Linux archive is then packed from that image, not from the rerun's build.
- An archive on the GitHub release stays, and `SHA256SUMS` is made from the archives the release holds.
- If an archive was taken off a release whose `SHA256SUMS` is there, the rerun adds another only when it has the very same bytes, and otherwise stops. Release a new version.
- An upload that was cut off can leave an unfinished asset, whose name GitHub then refuses. Delete that asset by hand and run again.

A release is of one commit, the one the tag names (`GITHUB_SHA`). The image carries the commit it was built from in its label `org.opencontainers.image.revision` (`scripts/build-image.sh`), and the release's notes name it in a line `Built from commit …`. An image of another commit is never pushed. If the version is already on GHCR from another commit, or the GitHub release names another, the run stops and publishes nothing more: the tag was moved after a run that stopped half way, and the archives of the new commit must not join what the old one published.

So a version tag is never moved or reused: a fix is a new version.

A server that cannot reach GHCR takes the image by `docker save` on a machine that can and `docker load` on the server, or the binary.

### A rehearsal

Run the `Release` workflow by hand on a branch (`gh workflow run release.yml --ref <branch>`). It builds and tests everything and packs both archives, under the version `0.0.0-rehearsal` or the one you give, and leaves them as the run's `archives` artifact. The job that publishes is skipped: it runs only for a pushed tag, and it alone has the rights to write. The upgrade test is part of a rehearsal: when it fails, the job **Linux binary and image** fails and **Archives** is skipped, and in a release **Publish** with it.

### The upgrade test

Before anything is published, the scoot last released loads targets and then the new image runs the same project against the same database, each by `docker run` as a user runs it, with the project's `engine` key changed between the two. It is `TestUpgradeFromTheLastRelease` (`cmd/scoot/upgrade_image_test.go`), and it checks that:

- a used run key still skips, and no row is loaded twice or missed under full, append and group replace;
- nothing asks for a full refresh;
- `status` shows the released engine's runs;
- where the release holds a migration, the older engine then refuses the state schema, names both versions and changes nothing.

**A failure stops the release:** it fails the job that **Archives** and **Publish** wait for. `TestAFailedUpgradeTestStopsTheRelease` (`internal/release_workflow_test.go`) holds the workflow to that on every pull request.

**It finds the last release by itself,** and no release needs an edit to it. It takes from GitHub the highest version published below the new one, or the highest of all for a rehearsal's `0.0.0`, and pulls that version's image from GHCR. Drafts and versions with a suffix, such as `1.2.0-rc1`, are passed over. It has a pipeline for each strategy: when a release brings a new one, add its pipeline once that release is out, since the older engine must know it too. **Merge is owed:** v0.1.0 has none, and 0.3.0, the first release that holds it, is out, so its pipeline, with a watermark, joins this test. The [saved records](#saving-a-releases-records) of 0.3.0 have it already, with a run with `--sweep` and a pipeline that reads data files, so later engines are tested on what each recorded.

To run it by hand, with Docker and `gh` logged in, on an image that is there:

```sh
make image test-upgrade VERSION=1.2.3-try
```

`make test-upgrade` alone builds nothing: `IMAGE` and `TAG` name another image. It needs an image with a version, not a `dev` build, which compares no `engine` key.

### Closing a migration

A migration stays open, and is added to, until the last ticket of its release is done. Then add its checksum to `releasedMigrations` in `internal/state/released_test.go`, as an empty string at first: the test then fails and prints it. Take the note that it is still open off it in `internal/state/migrate.go`. From then on `TestAReleasedMigrationIsNeverEdited` fails the build for any edit of it, and a later change is a new migration.

### What the release notes say of a migration

The first release to hold a migration says in its notes, beneath the lines the workflow wrote:

- **that nothing may run during the upgrade,** in any project of the same database;
- **that there is no going back** to the older engine;
- **when it builds an index:** that it does, how long that may take at what size, how to see the size, and what other runs do meanwhile ([how it is measured](run-record-indexes.md#how-long-the-migration-takes));
- **which targets are stopped,** in the one case the [compatibility contract](changing-the-records.md#the-compatibility-contract) allows that.

For migration 2, first in the release after v0.1.0:

> ## Upgrading from v0.1.0
>
> The first `scoot run` with this version changes the tables in which scoot keeps its records (`_scoot`), once in each environment. Every pipeline then loads on from where it was: nothing needs a full refresh, and run keys and past runs are kept.
>
> - **Run nothing during the upgrade.** Let every run in the environment's database end first, those of other projects included, and start no other until the first run with this version has ended. v0.1.0 does not notice that its tables change while it runs, and its run can fail.
> - **There is no going back.** After that first run v0.1.0 refuses the environment. Projects whose environments use the same database share these tables, so upgrade them together.
> - **The first run builds indexes on scoot's records, so pick a quiet time for it.** In an environment with a few thousand recorded runs that takes about a second. Measured on a development machine: 8 seconds with 500,000 recorded pipeline runs and 32 seconds with 1,500,000. By those figures it passes one minute at about 2,700,000. A slower server takes longer. To see how large your record is: `SELECT COUNT_BIG(*) FROM _scoot.pipeline_runs`.
> - **Runs that start in the same database meanwhile** wait for it for at most one minute and then fail; run them again. If the first run fails or is stopped while it builds the indexes, nothing has changed and the next run starts again.
> - **`plan` and `status` refuse until that first run is done,** and say that the next run will migrate the state schema.

For migration 3, first in the release that brings merge. It builds no index and stops no target. Its one step that can depend on the size of the record is the column it adds to `runs`: Enterprise edition adds it at once, and [other editions write it into every row](https://learn.microsoft.com/en-us/sql/t-sql/statements/alter-table-transact-sql), of which there is one for each run. That was not measured.

**When one release is the first to hold both,** an environment goes through migrations 2 and 3 in one first run. Use the text for migration 2, whose figures are those of its indexes, and add this:

> - **The same run makes room for the new `merge` strategy:** a table for what the next run goes on from, and columns for a merge's key, what it read and how late its rows were. Existing pipelines load as before, and nothing in a project has to change but its `engine` key. `status` shows the runs made before as it did.

**When a release with migration 2 is out already,** use this, with that version in place of `<version>`:

> ## Upgrading from <version>
>
> The first `scoot run` with this version changes the tables in which scoot keeps its records (`_scoot`), once in each environment, to make room for the new `merge` strategy. Every pipeline then loads on from where it was: nothing needs a full refresh, run keys and past runs are kept, and nothing in a project has to change but its `engine` key.
>
> - **Run nothing during the upgrade.** Let every run in the environment's database end first, those of other projects included, and start no other until the first run with this version has ended. A run of the older version that is overtaken stops with its target as it was.
> - **There is no going back.** After that first run the older version refuses the environment. Projects whose environments use the same database share these tables, so upgrade them together.
> - **It builds no index on scoot's records.** Coming from v0.1.0 it does: see the notes of <version>.
> - **`plan` and `status` refuse until that first run is done,** and say that the next run will migrate the state schema.

For migration 4, first in the release that brings sweep. It adds columns, builds no index and stops no target. As in migration 3, the one step that can depend on the size of the record is the column it adds to `runs`, which has a default; the six it adds to `pipeline_runs` are nullable. How long it takes was not measured.

**When one release is the first to hold migration 4 and an earlier one,** an environment goes through all of them in one first run. Use the text for the earlier ones, as above, and add this:

> - **The same run makes room for what a sweep finds,** `scoot run --sweep`: whether a run was asked for one, and how many rows it compared and found. Existing pipelines load as before. `status` shows no sweep for the runs made before, because no earlier version could make one.

**When a release with migration 3 is out already,** use this, with that version in place of `<version>`:

> ## Upgrading from <version>
>
> The first `scoot run` with this version adds columns to the tables in which scoot keeps its records (`_scoot`), once in each environment, to make room for what a sweep finds (`scoot run --sweep`). Every pipeline then loads on from where it was: nothing needs a full refresh, watermarks, run keys and past runs are kept, and nothing in a project has to change but its `engine` key.
>
> - **Run nothing during the upgrade.** Let every run in the environment's database end first, those of other projects included, and start no other until the first run with this version has ended. A run of the older version that is overtaken stops with its target as it was.
> - **There is no going back.** After that first run the older version refuses the environment. Projects whose environments use the same database share these tables, so upgrade them together.
> - **It builds no index on scoot's records.** Coming from v0.1.0 it does: see the notes of the first release after it.
> - **`plan` and `status` refuse until that first run is done,** and say that the next run will migrate the state schema.

For migration 5, first in the release that brings file sources. It adds nullable columns to `pipeline_runs`, makes the table of loaded files, which starts empty, and lets `load_state.run_id` be empty. It builds no index on a table that has rows, and stops no target. How long it takes was not measured.

**When one release is the first to hold migration 5 and an earlier one,** as 0.3.0 is, which holds 2 to 5, use the text for the earlier ones, as above, and add this:

> - **The same run makes room for file sources:** a table for the list of loaded files, and columns for what a pipeline that reads data files listed, read and left out. Existing pipelines load as before. `status` shows no files for the runs made before, because no earlier version could read one.

**When a release with migration 4 is out already,** use this, with that version in place of `<version>`:

> ## Upgrading from <version>
>
> The first `scoot run` with this version changes the tables in which scoot keeps its records (`_scoot`), once in each environment, to make room for file sources. Every pipeline then loads on from where it was: nothing needs a full refresh, watermarks, run keys and past runs are kept, and nothing in a project has to change but its `engine` key.
>
> - **Run nothing during the upgrade.** Let every run in the environment's database end first, those of other projects included, and start no other until the first run with this version has ended. A run of the older version that is overtaken stops with its target as it was.
> - **There is no going back.** After that first run the older version refuses the environment. Projects whose environments use the same database share these tables, so upgrade them together.
> - **It builds no index on scoot's records.** Coming from v0.1.0 it does: see the notes of the first release after it.
> - **`plan` and `status` refuse until that first run is done,** and say that the next run will migrate the state schema.

## Saving a release's records

Every later engine must load on from what a released one left in the state schema. So the repo holds, for each release, a database that its own published scoot left, and `TestARunGoesOnFromTheRecordsOfEveryRelease` (`internal/engine/local/records_test.go`) restores each, runs every strategy over it with today's engine and reads it with `status`. It runs on every pull request.

`internal/testdb/testdata/records/` has a directory for each release, and `SHA256SUMS`, the checksum of every file in them:

| Path | What it is |
|---|---|
| `<version>/project/` | The small project the release ran, whose names are all made up. From 0.3.0 it has a `local` source, and `files/` in it holds the data files that source had |
| `<version>/records.sql` | The database it left, as a T-SQL script: the state schema, the targets and the sources, each table with its keys, defaults, indexes and rows. `$(database)` stands for the database's name, and `$(files)` for the root of the `local` source. The login and host name of whoever ran it are replaced by made-up ones |

To save the records of 1.2.3, once it is published:

1. **Copy the project of the last release** to `internal/testdb/testdata/records/1.2.3/project/` and set its `engine` key to 1.2.3.
2. **Extend it if the release records something new**: a strategy, say. Add the pipeline to the copy and its steps to `saveScenario` in `internal/testdb/records_save_test.go`, which says what the runs are. An older release's records do not have the addition, so the scenario makes it, and the test asks for it, only where the project has the pipeline. 0.3.0 added a merge past a watermark, a run with `--sweep` and an append over data files. The scenario puts each data file under a root of its own with one fixed modified time, and a restore gives the test's copy that time again, so the files are those the list of loaded files holds.
3. **Run `make save-records RELEASE=1.2.3`** on Linux, with Docker and `gh` logged in. It downloads the published Linux archive, checks it against the release's `SHA256SUMS`, runs its scoot through the scenario in a database it makes and drops on the test SQL Server, and writes `records.sql` and the checksums. It fails, and writes nothing, if a run does not end as the scenario says, if the database holds something the script cannot (it names it), or if the script does not make the same database again.
4. **Check that `releasedMigrations` holds every migration of the release**, in `internal/state/released_test.go`: it was [closed](#closing-a-migration) before the tag.
5. **Read `records.sql`** for anything that is not made up, run `make test-one RUN='^TestARunGoesOnFrom' PKG=./internal/engine/local`, and commit.

**A saved file and a released migration are never edited.** `TestSavedRecordsAreAsTheyWereSaved` and `TestAReleasedMigrationIsNeverEdited` compare them with their checksums and need no database. A fault found in an old release's records stays in them: later engines must read what was really written.

## Rebuilding a released version

Check out the tag and build the image:

```sh
git checkout v1.2.3
make image VERSION=1.2.3
```

The two base images are pinned by digest, Go by its version and hash and the modules by `go.sum`. GCC is whichever GCC 11 AlmaLinux 9 has that day, so the bytes may differ from the published ones.

`scoot.exe` is built on Windows, with a MinGW-w64 GCC older than 16, by `scripts/build-windows.sh 1.2.3 <directory>` in Git's bash.

## Moving to a new Go

Dependabot does not read `GO_VERSION`. Change it and `GO_SHA256` in the `Dockerfile` together; the hash is the one [go.dev/dl](https://go.dev/dl/) gives for `go<version>.linux-amd64.tar.gz`. A Go patch is a patch release. For a new minor version of Go, move the `go` line of `go.mod` too (`internal/pins_test.go` holds the two together).

## Moving to a new DuckDB version

The driver moves by hand. Dependabot is told to ignore it.

1. **Bump the driver.** The driver version encodes the DuckDB version (DuckDB 2.1.0 is `v2.20100.x`):

   ```sh
   go get github.com/duckdb/duckdb-go/v2@v2.20100.0
   go mod tidy
   ```

   Change nothing else: no other file names the DuckDB version.
2. **Check that the streaming read is still there.** The load reads the extract table through `duckdb_execute_prepared_streaming`, a DuckDB C API call the binding marks deprecated (ADR 0014; the one call of it is `Scan` in `internal/duck/scan.go`).
3. **Run the full suite**, including the type round trip, and then the hand-run dev-server suite.
4. **Release as a minor version.**

## Dependabot

`.github/dependabot.yml` watches the Go modules, the Dockerfile's two images (the builder, which it keeps on Enterprise Linux 9, and the runtime base) and the workflow actions. It does not see the Go the Dockerfile downloads ([Moving to a new Go](#moving-to-a-new-go)). It ignores the DuckDB driver and the modules that come with it, and go-ora and go-mssqldb, which are held in `third_party/` and move by hand, for a named reason only ([The changed drivers](#the-changed-drivers)). Merging one of its pull requests is followed by a patch release when the change should reach users.

## The changed drivers

Scoot carries changes to go-ora and to go-mssqldb, and holds each changed driver as a directory in this repo rather than in a fork repository (ADR 0019). For each changed driver `third_party/` has three things:

| Path | What it is |
|---|---|
| `third_party/<name>/` | Upstream's module complete, tests and README included, with scoot's changes applied. It keeps upstream's `go.mod`, module path and licence file. `go.mod` names it by a `replace` |
| `third_party/<name>.patches/` | Each of scoot's changes as a numbered patch file, one change a file, as `git diff` writes it: `0001-<what>.patch`, `0002-…` |
| `third_party/<name>.manifest` | The upstream module, its version and the `h1:` hash the Go proxy gives its zip |

The copies keep upstream's licences, which scoot's Apache License 2.0 does not cover: go-ora is MIT and go-mssqldb BSD-3-Clause. Scoot's patches to each are contributed under that upstream's licence. `NOTICE` at the root says so.

`make third-party` is the rebuild check. For every directory it downloads the manifest's module from the Go proxy, fails if the hash is not the manifest's, applies the patches in order, fails on any file that differs from the directory byte for byte, and then builds the directory for linux/amd64 and windows/amd64. The pull request workflow runs it as the job **Changed drivers**, with no module cache, and it is a required check. A change to a file under `third_party/` with no patch for it fails there.

`third_party/` is marked `-text` in `.gitattributes`, so no checkout converts a line ending. Each directory is a module of its own: `go vet`, the lint and `go test ./...` pass by it, and `make check` leaves it out of `gofmt`. Upstream's own tests are kept but not run; at the pinned commit some of go-ora's test packages do not build or pass as upstream has them. Only `internal/oracle` and the tests' fixtures (`internal/testdb`) may import go-ora, and only `internal/mssql` and the tests' fixtures may import go-mssqldb (`internal/imports_test.go`). A test may import either only where its package may, or where that file's list `testDrivers` names it and says why.

### What go-ora carries

The list is closed at these eight; any other change is a decision of its own and a patch file of its own.

1. An error is built only when it is returned (`GetStringCoder`).
2. One coder a result column, where one was copied for every value.
3. One byte read from the input buffer without a slice.
4. A raw sink: each column's bytes as the server sent them, handed to the caller.
5. A description of each result column (type code, character set, size).
6. Long values and the zoned timestamp handed over raw.
7. `DrainRawContext`, so a done context ends the drain.
8. A refused native encryption or integrity level returns the server's ORA-12660, where the driver reported ORA-00001.

### What go-mssqldb carries

Five changes; any other is a decision of its own and a patch file of its own. A SQL Server source is read through the first and the load is written through the second. The third, the fourth and the fifth are fixes of upstream's own code.

1. A raw row sink (`WithRawRows`, in `scoot_rawrows.go`): each value's bytes as the server sent them, handed to the caller, with no Go value or row made. It ends promptly when the read's context is done. It adds 22 lines to `token.go`, the only file of upstream's that is edited. A `sql_variant` or an encrypted column is refused by name.
2. A bulk copy of rows already encoded (`StartEncoded` and `WriteEncoded`, in `scoot_encodedbulk.go`): the caller sets each column's wire type, size, precision and scale, is given the columns, and sends the rows it has encoded. It edits no file of upstream's.
3. TDS 8 is a version at least as new as TDS 7.4 (`tdsVersionAtLeast`, in `tds.go`, and the four comparisons that use it, in `bulkcopy.go` and `mssql.go`). A server reports TDS 8 as `0x08000000`, a number below every TDS 7 version's, and the driver compared versions as numbers. Under `encrypt: strict` it framed a bulk copy as before TDS 7.2, which SQL Server refuses with error 4816, and sent a `time.Time` parameter as `datetime`. It is upstream's issue 520 and its pull request 521, open in December 2026: drop the patch when a version that has the fix is taken.
4. A closed connection's buffer is reused only once its reader has ended (`Conn.Close`, in `mssql.go`). The driver keeps the 64 KiB read and write buffers of closed connections in a pool and gives the next connection made one of them. A statement that returns early, as one does whose context is done once scoot has closed the socket under it, leaves its response reader running for a moment, and `Close` returned the buffer all the same, so two connections held the same memory (#242, a race detector report). `Close` now closes the socket first and returns the buffer only when the reader has ended; otherwise the buffer is left to the garbage collector. `internal/mssql/load_test.go` holds it, under the race detector only. It is upstream's pull request 497, open in December 2026, which makes the same change but returns the buffer to the pool once the reader ends: drop the patch when a version that has the fix is taken.
5. A bulk copy reads the query for its table's columns to its end (`getMetadata`, in `bulkcopy.go`). It closed that query as soon as it had the columns, which sent the server a cancel when the end of the reply had not arrived, and failed the copy when the server did not confirm the cancel within five seconds: the load then said that the connection was lost (#312, #314). `internal/mssql/tds8_test.go` holds it, against a server that confirms no cancel. No issue or pull request of upstream's was found for it in December 2026.

`internal/mssql/rawrows_test.go` and `internal/mssql/encodedbulk_test.go` hold the first two against a real SQL Server. `internal/mssql/tds8_test.go` holds the third against a server of its own, which only records what a TDS 8 session is sent, and the Windows job's pipeline under `encrypt: strict` holds it against SQL Server 2022.

### Taking a newer upstream version

Only for a named reason: a fix scoot needs, a security advisory, or a Go or DuckDB upgrade that forces it. Dependabot leaves the drivers alone. The commands are written for go-ora; for go-mssqldb the module is `github.com/microsoft/go-mssqldb`, the name in `third_party/` is `go-mssqldb`, and the `require` line in `go.mod` moves with the manifest (`internal/pins_test.go` names the version too).

1. **Download the new version** and note its directory and hash:

   ```sh
   go mod download -json github.com/sijms/go-ora/v3@<version>
   ```

   Put `<version>` and the `Sum` it prints in `third_party/go-ora.manifest`.
2. **Replace the directory with upstream's and apply the patches in order:**

   ```sh
   rm -rf third_party/go-ora
   cp -r "<Dir from step 1>" third_party/go-ora && chmod -R u+w third_party/go-ora
   for p in third_party/go-ora.patches/*.patch; do git apply --directory=third_party/go-ora "$p" || break; done
   ```

3. **Mend any patch that no longer applies.** Make the change by hand on top of the patches before it, then write that patch again from the difference, under the same number and name: still one change a file.
4. **Run `make third-party`** until it passes. Add the directory with `git add -f`: upstream's own `.gitignore` inside it could leave a file out.
5. **Before it merges** it passes the integration suite. For go-mssqldb, also the SQL Server write floor measured on a runner; the read floor is held by the figure last recorded. For go-ora, also the round trip of every mapped Oracle type through scoot's decoders (kept as a test: on XE 21 in CI, and by hand on the code-page Oracle with `make test-one-codepage`), and the Oracle read floor measured on a runner. Once merged, the owner runs the Oracle round trip against a 19c by hand, recording the verdict only.
6. **Release as a minor version.**

Nothing is offered upstream for now. The patch files would apply to a real fork as commits; moving to one is a changed `replace` line and a deleted directory.

### Advisories

A directory `replace` has no version, so advisory tools cannot match the changed driver. `govulncheck` (v1.11.0, run on 22 December 2026 against a module that imports go-ora through this `replace`) lists it by its directory path with no version, not as `github.com/sijms/go-ora/v3`, and so would report no advisory for it whatever the database held; the Go vulnerability database had no entry for go-ora that day. go-mssqldb is held the same way, so the same is expected of it; that was not run. Watch both upstreams' advisories against the manifests' versions by hand.

