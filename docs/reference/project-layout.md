# The files of a project

For the person who writes a project's files: which files a project has, how they are named and how their YAML is read.

| File | Its page |
|---|---|
| `scoot_project.yaml` | [The project file](project-file.md) |
| `sources/<name>.yaml` | [Oracle](oracle-source.md), [SQL Server](sqlserver-source.md), [SSAS](ssas-source.md), [`local`, `sftp`, `ftp` and `s3`](data-files.md) |
| `pipelines/**/<name>.yaml` | [The pipeline file](pipeline-file.md) |

```
scoot_project.yaml         the project file
sources/<name>.yaml        one file per source; flat
pipelines/**/<name>.yaml   one file per pipeline; subdirectories are only for your own order
queries/                   .sql files that pipelines refer to
```

[`scoot init`](scoot-init.md) writes a project file and the three directories, with no source or pipeline in them.

A pipeline's or source's name is its file's base name, matching `[a-z][a-z0-9_]*` and at most 64 characters. There is no `name:` key, and pipeline names are unique across the project whatever the directory. Files end in `.yaml`; a `.yml` file is an error. YAML is plain: no anchors, aliases, merge keys, custom tags or second document. An unknown key, a duplicate key or a wrong type is an error. A value is read as the field's type says, so `no`, `012` and `2024-01-01` stay as written in a string field. JSON Schemas for each file kind are in [`schemas/`](../../schemas/).

## A source file

`type` is `oracle`, `sqlserver`, `ssas` (see [SSAS](ssas-source.md)), or `local`, `sftp`, `ftp` or `s3`, a place where data files live (see [Files](data-files.md)); a source has one connection, the same in every environment.
