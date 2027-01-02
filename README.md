# Scoot

Loads data into SQL Server, safely and one run at a time.

Scoot loads data into SQL Server. It reads from Oracle, SQL Server and SSAS, and from CSV, Parquet and Excel files, and each load is a short YAML file that says where the rows come from, which table they land in, and how they change it: replace it, add to it, replace part of it, or merge into it. A load either happens whole or leaves your table as it was, so when a run fails you fix the cause and run it again. Scoot is one program, shipped as a container image or a binary for Linux or Windows, and loading is all it does. It doesn't schedule: Airflow, or you, decide when it runs.

The name is the idea: a small runabout for a job that usually gets a lorry.

New here? [Load your first CSV file](docs/tutorials/load-your-first-csv-file.md) takes you from an empty folder to rows in a table, and needs Docker, Git and a bash or zsh terminal. Scoot uses a few words in a fixed sense, and the [glossary](GLOSSARY.md) has each of them.

## A project

A project is a folder of YAML files, with the `.sql` files they refer to:

```
scoot_project.yaml         the project: name, engine version, environments
sources/<name>.yaml        one source per file
pipelines/**/<name>.yaml   one pipeline per file
queries/                   .sql files that pipelines refer to
```

A pipeline is one load. It names a source, says what to read there, names its target and declares its strategy. This one keeps a table of sales orders up to date, reading only the rows that changed since its last run:

```yaml
# pipelines/sales/sales_order_header.yaml
source: aw_sqlserver
table: Sales.SalesOrderHeader
target: sales.sales_order_header
strategy: merge
key: [SalesOrderID]
watermark: ModifiedDate
tags: [nightly]
```

That is the whole file. The connection is in the source's own file, and the SQL Server you load is an environment of the project, such as dev or prod, so one project loads either. The rows a pipeline reads in one run are its extract, and scoot checks them against the target before it writes any.

Two more words come up early. A full refresh discards a target's rows and loads them again from the source. A run key is a label you give a run, so that a scheduler can try a failed run again and skip what already succeeded.

## The commands

| Command | Does |
|---|---|
| [`scoot init`](docs/reference/scoot-init.md) | Starts a project: a project file with one environment, and no source or pipeline |
| [`scoot validate`](docs/reference/scoot-validate.md) | Checks the project's files without connecting to anything |
| [`scoot plan`](docs/reference/scoot-plan.md) | Shows what a run would do to each target, and reads no source row |
| [`scoot run`](docs/reference/scoot-run.md) | Runs the selected pipelines, one at a time, against one environment |
| [`scoot status`](docs/reference/scoot-status.md) | Shows how each pipeline's last run ended |
| [`scoot preview`](docs/reference/scoot-preview.md) | Shows what a pipeline would read from one data file, and what became of each row, without loading it |
| [`scoot suggest`](docs/reference/scoot-suggest.md) | Drafts a pipeline file from a workbook, for a person to check |
| [`scoot files`](docs/reference/scoot-files.md) | Lists the data files recorded as loaded, forgets one, or accepts one without loading it |
| [`scoot doctor`](docs/reference/scoot-doctor.md) | Checks that this machine or container can run the project |
| [`scoot --version`](docs/reference/releases.md) | Prints the engine and DuckDB versions |

Each command's page has its flags, its exit codes and the document it prints.

## Read next

[The documentation](docs/README.md) lists every page by what you are trying to do. Some places to start:

| You want to | Start at |
|---|---|
| Try scoot | [Load your first CSV file](docs/tutorials/load-your-first-csv-file.md), the tutorial |
| Put scoot on a server | [Install scoot](docs/how-to/install-scoot.md): installing the binary or loading the image |
| Load your own tables and files | [The how-to guides](docs/README.md#how-to), one goal a page |
| Run scoot on a schedule | [Call scoot from Airflow](docs/how-to/call-scoot-from-airflow.md) |
| Look up a key, a flag or a code | [The reference pages](docs/README.md#reference), and [the codes](docs/reference/codes.md) for a code from a log |
| Know why a load is safe to run again | [How a run works](docs/explanation/how-a-run-works.md) |
| Know what is tested | [What is tested](docs/reference/what-is-tested.md) and [what you may rely on](docs/reference/what-you-may-rely-on.md) |
| Change scoot | [The step 1 spec](docs/specs/step-1-engine-cli.md), the [decision records](docs/adr/), and how to [test](docs/maintainers/testing.md), [benchmark](docs/maintainers/benchmarks.md), [change scoot's records](docs/maintainers/changing-the-records.md), [index the run record](docs/maintainers/run-record-indexes.md), [measure a merge](docs/maintainers/merge-on-a-large-target.md), [measure an Oracle fetch](docs/maintainers/oracle-rows-a-fetch.md), [load the docs' dataset](docs/maintainers/the-dataset.md), [have the docs read cold](docs/maintainers/the-cold-read.md), see [where SSAS departs from its documents](docs/maintainers/where-ssas-departs-from-its-documents.md) and [release](docs/maintainers/releasing.md), which also says how [the changed drivers](docs/maintainers/releasing.md#the-changed-drivers) are held |

## Licence

Scoot's own code is licensed under the Apache License 2.0: [LICENSE](LICENSE), with the copyright line in [NOTICE](NOTICE). The copies of the Go drivers in `third_party/` keep their upstream licences, MIT for go-ora and BSD-3-Clause for go-mssqldb, and scoot's changes to them are under those licences too. The SSAS client in `internal/xmla/` is a derivative of the xmla extension under the Apache License 2.0, with its own [licence](internal/xmla/LICENSE) and [attribution](internal/xmla/ATTRIBUTION.md). Every module linked in is under its own licence, whose text each release carries. The tutorial's data file is an extract of Microsoft's Adventure Works sample database, which Microsoft publishes under the [MIT licence](docs/tutorials/first-csv-file/ADVENTURE-WORKS-LICENSE.txt).
