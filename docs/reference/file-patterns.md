# File patterns

For the person who writes a project's files: how `files` picks data files by a pattern, and how `settled_for` leaves a file that is still being written. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

| Key | Described |
|---|---|
| `files`, `except`, `no_files` | [Picking files by a pattern](#picking-files-by-a-pattern) |
| `settled_for` | [A file still being written](#a-file-still-being-written) |

## Picking files by a pattern

```yaml
# part of a pipeline file
files: drop/**/{region}/sales-{month}.csv
except: ["**/sales-old*.csv"]
no_files: ok
```

The pattern is matched against the whole name under the root.

| Written | Matches |
|---|---|
| `*` | Any run of characters within one folder's or file's name, none included |
| `?` | One character, never a `/` |
| `**` | Any number of whole folders, none included. It stands between slashes or first, and a file's name follows it: `drop/**/*.csv` |
| `{month}` | A name part: as `*`, but at least one character. The text it matches is a value |
| `~` before `*`, `?`, `~`, `{` or `}` | That character itself. Before anything else a `~` is a `~` |

There is nothing else: no character classes, no list of alternatives and no regular expressions. In YAML, put a pattern in quotes when it starts with `*` or `{`.

- **A name part is a column of that name,** with no further line. It holds the text exactly as matched, as `nvarchar(450)`, and may be NULL by its definition. An entry under its name in `columns` gives it a type: see [File columns](file-columns.md).
- **A name the list of loaded files cannot hold fails the pipeline run** before anything is read, and blocks `plan` (`invalid_file_name`): a matching file whose name under the root is over 450 characters, ends in a space, or is not valid UTF-8. Rename the file, or leave it out with `except`.
- **A name that fits in more than one way fails the pipeline run** and blocks `plan` (`ambiguous_file_name`), when the ways give a name part different texts. `sales-2026-10-north.csv` fits `sales-{month}-{region}.csv` as month `2026` and as month `2026-10`, and scoot picks neither. Write a tighter pattern, put the value in a folder's name, or leave the file out with `except`.
- **`except` is a list of patterns without name parts.** A file that fits one is not a matching file. So under `group_replace` a loaded file that `except` now leaves out leaves its group: its rows go from the target when the group is next read, and `plan` and the run warn first (`loaded_files_gone`).
- **A wildcard or a name part never matches a name or folder that starts with `.` or `~$`,** such as the lock file Excel leaves beside an open workbook. A pattern that writes those characters out picks one: `.archive/*.csv`.
- **No matching file fails the pipeline run** and blocks `plan` (`no_matching_file`): a mistyped pattern and a moved folder look the same as a quiet month. Where an empty folder is right, write `no_files: ok`, its one value. The pipeline run then succeeds, changes nothing and creates no target, whatever `allow_empty` says.
- A root or a folder that cannot be listed fails all the same, and so does a folder the pattern names before its first wildcard or name part that is not there (`source_metadata_failed`): `in/sales-*.csv` needs the folder `in`. An `s3` source cannot tell such a folder from an empty one, since a bucket has only names, and there it is `no_matching_file`, or a success under `no_files: ok`.
- **Files are read in the order of their names,** byte by byte, so a capital letter comes before a small one.
- **`validate` refuses** a pattern that starts with `/`, ends in `/` or holds a folder `..`, two name parts of one name whatever the case, two name parts with nothing between them, `**` beside other characters, and a name part in `except`.

## A file still being written

A supplier's upload can stall half way, and a file that is half there looks like a whole one. `settled_for` has a run leave a file until nothing has written to it for that long:

```yaml
# part of a pipeline file
files: in/orders-*.csv
format: csv
settled_for: 15m
```

- **A matching file is left for a later run until it has gone unmodified for the settling time,** under every strategy. Its age is counted from its modified time to the clock of the machine the run is on, taken once as the run starts. So a file dated ahead of that clock is left as well, until the clock has passed its date by the settling time.
- **It is written as whole numbers with their units,** `d`, `h`, `m` and `s`, the larger first: `90s`, `15m`, `1h30m`, `2d`. `validate` refuses anything else.
- **Where every matching file is too young the pipeline run succeeds and changes nothing.** That is not "no matching file", so it needs no `no_files: ok`.
- **A loaded file that is being written again is left too.** It is not compared with what was loaded, and stops no `append` pipeline, until it has settled.
- **Under `full`, and in a full refresh, the target is without the rows of a new file still settling** until a later run reads it.
- **A loaded file that is being written again holds what a run would replace.** Under `full`, and in a full refresh, that is the whole target: the run reads nothing and succeeds, since reading the others would replace every row without the rows that file gave. Under `group_replace` it is the file's group: no file of the group is read, its new files wait with it, and the other groups are read as ever. `plan` and the run warn with `held_while_settling`, naming the files that hold and counting those that wait, and a run reads the group, or every matching file, once they have gone unmodified for the settling time.
- A target that was dropped is held by nothing.
- **Under `group_replace` a new file still settling is no reason to read its group,** and a group that is read for another file is read without it, and again once it settles.
- **A file modified after the run listed it, and so not settled when it is read, fails the pipeline run** with the target untouched.
- **Without `settled_for` a run reads whatever is there.** It notices a file that changes while it reads it, and not one whose upload has stalled.
- A supplier who uploads under another name and then renames the file needs no settling time.
- **An [`ftp` source](ftp-source.md) takes `settled_for` only where its server offers `MLSD`.** Any other server's listing does not say how old a file is, so `plan` blocks the pipeline and a run fails, with `settling_time_unknown`, before any file is fetched.
