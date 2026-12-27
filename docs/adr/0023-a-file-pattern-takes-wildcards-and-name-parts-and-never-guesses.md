# A file pattern takes wildcards and name parts, and a pipeline run fails where a name is ambiguous or nothing matches

A pipeline that reads data files declares one file pattern, relative to the root: `files: 2026/sales-{month}-{region}.csv`. ADR 0022 has group replace pick its file set by values read from a file's name, so those values must come from the listing alone, before anything is fetched.

**The pattern is matched against the whole name under the root,** with `/` between folders on every source kind, and case counts, as ADR 0021 compares names. `*` is any run of characters within one folder, `?` is one character, and `**` is any number of folders. `~` before one of these makes it literal, as in the pattern that picks sheets. A name part, `{month}`, matches as `*` does but takes at least one character, and its matched text is a value. An optional `except:` holds patterns without name parts, and a data file that fits one is not a matching file.

Turned down:

- **A regular expression,** as several loaders take. It says everything, and an author who meant `sales.csv` picks `salesXcsv`. Named groups would have carried the values, at the price of a second dialect beside the sheets'.
- **Character classes and `{a,b}` alternatives.** Braces now mean a name part, and nothing asked for the rest.
- **A list of file patterns.** Each would need the same name parts. `**`, `except:` or a second pipeline covers the cases seen.

**Scoot never picks between two readings of a name.** `sales-2026-10-north.csv` fits `sales-{month}-{region}.csv` as month `2026` and as month `2026-10`. A name that fits in more than one way, with a name part involved, fails the pipeline run and the plan, naming the data file and two of the readings. The author writes a tighter pattern, or puts the value in a folder's name.

Turned down:

- **The shortest or the longest match.** Either is a guess that loads rows under the wrong month without a word, and under group replace replaces the wrong group.

**No matching file fails the pipeline run.** A mistyped pattern and a moved folder look the same as a quiet month, and only the author knows which it is. A pipeline whose folder is emptied between deliveries declares `no_files: ok`; the run then succeeds and changes nothing. A root or folder that cannot be listed fails whatever is declared.

Turned down:

- **Succeeding with a warning.** A nightly run that has read nothing since the folder was renamed would stay green.
- **Failing only until a first file has loaded.** The renamed folder is the same case, a year in.

## Consequences

- **A name part whose text does not fit its column's type is still on a matching file,** and fails the pipeline run before anything is fetched, naming the file and the text. Not matching would lose the file in silence. The check is made on every matching file, loaded files included, since group replace needs each one's values.
- **A wildcard never matches a name or a folder that starts with `.` or `~$`:** the lock file Excel leaves beside an open workbook fits `*.xlsx`. A pattern that writes those characters out picks such a file.
- **Scoot lists from the part of the pattern before its first wildcard or name part,** and matches the rest itself, because S3 filters by prefix only. No listing is capped; `plan` and `run` say how many names were listed and how many matched.
- **Data files are read in the order of their names,** byte by byte. No strategy needs an order (ADR 0022), and a fixed one makes a failure repeatable.
- **A name part in a sheet's name is not known before the fetch.** It is a value like any in the rows and never decides which data files group replace reads. One name is used in the file pattern or the sheet pattern, not both.
- **A settling time, `settled_for: 15m`, leaves a matching file out of the file set** until it has gone unmodified that long, under every strategy. It is not "no matching file". An `ftp` source whose server gives listing times without a zone fails such a run, since the age cannot be told.
- **`validate` refuses** a pattern that starts with `/` or holds `..`, two name parts of one name, and two name parts with nothing between them.
