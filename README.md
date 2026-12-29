# Scoot

Scoot loads data from source systems into tables on a SQL Server target. A **project** of YAML files declares **sources** and **pipelines**; each pipeline reads one **extract** from a source and loads it into one **target** table under a **strategy**: full, append, group replace or merge. Scoot runs as a container **image**, or as a native program on Linux or Windows (a **binary**), one run at a time, and is called by Airflow or by hand. It does no scheduling of its own.

The words used here (project, source, source kind, source query, driver, pipeline, target, environment, extract, strategy, run, run key, full refresh, release, image, binary) mean what [GLOSSARY.md](GLOSSARY.md) says.

## Read next

| You are | Read |
|---|---|
| Writing pipelines | [The reference pages](docs/README.md): the three file kinds, strategies, column overrides, the clustered index, selectors and tags, and what to cast in a query |
| Running scoot on a server | [The how-to pages](docs/README.md#how-to): connecting with TLS, working data, installing the binary or loading the image, recovering from a failed run, and what you may rely on |
| Calling scoot from Airflow | [Call scoot from Airflow](docs/how-to/call-scoot-from-airflow.md): one thin example DAG |
| Changing scoot | [The step 1 spec](docs/specs/step-1-engine-cli.md), the [decision records](docs/adr/), and [how to test](docs/maintainers/testing.md), [benchmark](docs/maintainers/benchmarks.md), [change scoot's records](docs/maintainers/changing-the-records.md), [index the run record](docs/maintainers/run-record-indexes.md), [measure a merge](docs/maintainers/merge-on-a-large-target.md), [measure an Oracle fetch](docs/maintainers/oracle-rows-a-fetch.md) and [release](docs/maintainers/releasing.md), which also says how [the changed drivers](docs/maintainers/releasing.md#the-changed-drivers) are held |

## A project

```
scoot_project.yaml         the project: name, engine version, environments
sources/<name>.yaml        one source per file
pipelines/**/<name>.yaml   one pipeline per file
queries/                   .sql files that pipelines refer to
```

A pipeline names a source, says what to read, names its target and declares its strategy:

```yaml
# pipelines/finance/fact_activity.yaml
source: oracle_prod
table: FIN.ACTIVITY
target: stg.fact_activity
strategy: group_replace
group_by: [MONTH_START, REGION]
tags: [nightly]
```

## The commands

| Command | Does |
|---|---|
| `scoot validate` | Checks the project's files without connecting to anything |
| `scoot plan` | Shows what a run would do to each target, reading metadata only |
| `scoot run` | Runs the selected pipelines, one at a time, against one environment |
| `scoot status` | Shows how each pipeline's last run ended |
| `scoot preview` | Shows what a pipeline would read from one data file, and what became of each row, without loading it |
| `scoot suggest` | Drafts a pipeline file from a workbook, for a person to check |
| `scoot files` | Lists the data files recorded as loaded, forgets one, or accepts one without loading it |
| `scoot doctor` | Checks that this machine or container can run the project |
| `scoot --version` | Prints the engine and DuckDB versions |

```sh
docker run --rm --env-file dev.env -v "$PWD":/project:ro scoot:0.3.0 plan
docker run --rm --env-file dev.env -v "$PWD":/project:ro scoot:0.3.0 run --select tag:nightly
```

The same two with the binary, from the project's directory. The variables an env file gives the image are the shell's own here:

```sh
export SCOOT_DEV_HOST=sql01   # and every other variable the project refers to
scoot plan
scoot run --select tag:nightly
```

In PowerShell on Windows:

```powershell
$env:SCOOT_DEV_HOST = "sql01"   # and every other variable the project refers to
.\scoot.exe plan
.\scoot.exe run --select tag:nightly
```

Exit codes: 0 did its job and found nothing bad; 1 did its job and reports a problem (a failed pipeline run, a blocked plan); 2 could not do its job. SQL Server connections are encrypted by default, and an Oracle connection is as the server and the author's settings make it. Scoot writes only to targets it created, and retries nothing itself: recovery is running it again.

`scoot run --sweep` has each merge that reads a table or a query past a watermark compare the key and the watermark column of every source row with its target first, and read again what is missing or different: the rows that arrived later than its overlap reaches. `scoot plan --sweep` previews it. It is refused beside `--full-refresh`, `--reread` and `--reread-from`. [Find and load the rows a merge missed](docs/how-to/find-and-load-the-rows-a-merge-missed.md#finding-what-a-merge-missed) says when to run one.

## Licence

Scoot's own code is licensed under the Apache License 2.0: [LICENSE](LICENSE), with the copyright line in [NOTICE](NOTICE). The copies of the Go drivers in `third_party/` keep their upstream licences, MIT for go-ora and BSD-3-Clause for go-mssqldb, and scoot's changes to them are under those licences too. The SSAS client in `internal/xmla/` is a derivative of the xmla extension under the Apache License 2.0, with its own [licence](internal/xmla/LICENSE) and [attribution](internal/xmla/ATTRIBUTION.md). Every module linked in is under its own licence, whose text each release carries. The tutorial's data file is an extract of Microsoft's Adventure Works sample database, which Microsoft publishes under the [MIT licence](docs/tutorials/first-csv-file/ADVENTURE-WORKS-LICENSE.txt).
