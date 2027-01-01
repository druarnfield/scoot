# File sources spec: CSV, Parquet and Excel files from local disk, SFTP, FTP and S3

Assembled on 27 December 2026 from the closed tickets of [the map](https://github.com/druarnfield/scoot/issues/333), ADRs 0020 to 0029 and the glossary. It is written as an addition to the [step 1 spec](step-1-engine-cli.md) and the specs built since (merge, reread, sweep, the records foundation): anything this document does not mention behaves as they say. It states the final rule only: where a later ticket amended an earlier one, the amended rule is written here. Words in the glossary (`GLOSSARY.md`) are used as defined there. Facts about today's code are read from `main` at `11b5e1a`.

The reasons for each rule, and what was turned down, are in the ADRs and are not repeated. Where this document and an ADR disagree, the ADR is right and this document has a fault.

**How to read the markings.**

| Mark | Meaning |
|---|---|
| **Run** | Run on a prototype or spike branch, against generated files, public workbooks or containers. Never against the product, which has none of this yet |
| **Not run** | Agreed in conversation or read from source and docs. Nothing was run |
| **Not established** | Nobody knows. The build finds out, and says so in its pull request |
| **Set in the build** | A figure this spec leaves open on purpose, with who fixes it and when |

The owner settled seven points for this document on 27 December 2026: the build order, the order inside the Excel work, a speed floor for CSV, the test seams, the names that become a contract, four amendments to ADR 0028, and the `format:` key. They are written in, and listed under Further Notes.

## Problem Statement

The team's warehouse is also fed by files: a CSV export dropped on a share each night, Parquet files in a bucket, and workbooks that people in finance and operations keep by hand and send each month. Scoot reads only Oracle, SQL Server and SSAS, so these loads are scripts and hand-built DAGs, each with its own idea of which files it has already loaded.

The workbooks are the hard part. They are laid out for a person: a title above the table, a header over three merged rows, subtotals and section headings among the rows, a footnote below, dates typed as text, `n/a` for nothing. Next month a column has moved and the sheet has a new name. Tools that read them guess the types from the first rows, load a total as if it were a sale, and say nothing when a file changes shape.

There is no tool that lets the team declare "these files, read this way, into this table" in a reviewable file, see what would be read before it is loaded, load each file once, and be told the cell when a value does not fit.

## Solution

Scoot reads data files. A pipeline names a **file source**, a **file pattern**, one **format** and the columns to load, and scoot loads the matching files into a SQL Server target under the same four strategies, with the same all-or-nothing pipeline run, as a pipeline that reads a database.

- A **file source** says where files live, down to a root: `local` (a mounted share included), `sftp`, `ftp` (FTPS included) or `s3` (S3-compatible stores included). Every secret is a named environment variable, and scoot uses no credential it was not pointed at.
- The pipeline declares the **format**, `csv`, `parquet` or `excel`, and how it is read. Scoot guesses nothing: not a type, not a delimiter, not a header row, not which of two readings of a file name was meant.
- **The columns listed are the whole table.** A column is found by its header's name, so a file whose columns move still loads, and one that loses a column fails by name.
- For a **workbook**, the author says which sheet and which rows count, in a few lines: the columns every row of data has, the text that marks a row to drop, where the table ends, what to fill down, which heading becomes a column. A row that is neither data nor declared as something to drop fails the run.
- **A value that does not fit its declared type fails the pipeline run** with the target untouched, and the error names the data file, the sheet and the cell, or the CSV record, with the key that would have made it fit.
- **Each data file loads once.** Scoot records every loaded file by its name and its SHA-256, with no bound on the list. A file changed under its name stops an `append` and is read again by a `merge`. `group_replace` reads whole groups of files, so a month that arrives in two files is never replaced by half of itself.
- `scoot preview` shows what scoot would read from a file, row by row, and what became of each row. `scoot plan` shows which files a run would read and why, without reading a row into a table. `scoot files` lists the loaded files and lets an operator forget or accept one. `scoot suggest` drafts a workbook's declaration for a person to check.
- Scoot reads `.xlsx` and `.xlsm` workbooks with a format reader of its own, decryption included, and loads no DuckDB extension.

## User Stories

**Declaring where files live**

1. As a pipeline author, I want to declare a folder, an SFTP server, an FTP server or a bucket once as a source, so that many pipelines read from it without repeating its address and secrets.
2. As a pipeline author, I want one source to feed a CSV pipeline and an Excel pipeline, so that a bucket is not declared twice with the same secrets.
3. As a pipeline author, I want a mounted share to be a `local` source, so that scoot holds no credential for it.
4. As a pipeline author, I want an address key to be a literal or a reference to an environment variable, so that dev and prod read different roots from one source file.
5. As a pipeline author, I want every secret given only as a named environment variable, so that no secret is ever in a project file.
6. As a security reviewer, I want scoot to use no AWS profile, instance role, SSH agent or key file it was not pointed at, so that a run on a developer's machine cannot reach a production bucket by accident.
7. As a pipeline author, I want an SFTP source refused until it says how the host key is checked, so that I never connect to an unchecked server without having written so.
8. As a pipeline author, I want a host key that does not match to show the key the server presented and its type, so that I can check it and copy it into the source file.
9. As a pipeline author, I want FTP to be encrypted unless I write otherwise, so that a password is never sent in the clear by default.
10. As a pipeline author, I want the certificate keys I know from SQL Server sources to mean the same for FTPS and S3, so that one word means one thing across source kinds.
11. As an on-call engineer, I want every secret of a file source redacted from logs and errors, a private key line by line, so that a failed run leaks nothing.

**Picking files**

12. As a pipeline author, I want to name one file by its path, so that the simplest load takes one line.
13. As a pipeline author, I want a pattern with `*`, `?` and `**`, so that a pipeline reads a folder that gains a file a day.
14. As a pipeline author, I want to leave files out with `except:`, so that a second pipeline or a stray file is not picked up.
15. As a pipeline author, I want a part of a file's name, such as a month or a region, to become a column by writing `{month}` in the pattern, so that rows carry what only the file's name says.
16. As a pipeline author, I want a file name that fits my pattern in two ways to fail and show both readings, so that rows never load under the wrong month.
17. As a pipeline author, I want a name part that does not fit its type to fail before anything is fetched, naming the file and the text, so that a misnamed file is not lost in silence.
18. As a pipeline author, I want no matching file to fail the run unless I declare `no_files: ok`, so that a mistyped pattern or a renamed folder does not stay green for a year.
19. As a pipeline author, I want Excel's lock file and hidden files passed over by a wildcard, so that `*.xlsx` does not pick up `~$report.xlsx`.
20. As a pipeline author, I want to declare a settling time, so that a file still being uploaded is left for the next run.
21. As a pipeline author, I want files read in the order of their names, so that a failure is repeatable.

**Columns and types**

22. As a pipeline author, I want the columns I list to be the whole table, so that a new column in someone's export never reaches my target unasked.
23. As a pipeline author, I want columns found by header name and not by position, so that a reordered file loads correctly.
24. As a pipeline author, I want a listed column that a file lacks to fail by name, unless I mark it `optional`, so that a lost column is noticed.
25. As a pipeline author, I want to write a column's type as a SQL Server type, as I do for a database pipeline, so that a project has one vocabulary.
26. As a pipeline author, I want `1,200`, `(9.00)`, `£124.00` and `15%` refused until I declare the mark, the brackets, the symbol or the percentage, so that `1,200` is never read as 1.2 or 1200 by a guess.
27. As a pipeline author, I want to list the date formats a column may hold, in the letters of T-SQL's `FORMAT()`, so that dates typed as text load.
28. As a pipeline author, I want a date that fits two of my formats with different results to fail, so that `03/04/2026` never loads as whichever format I listed first.
29. As a pipeline author, I want to list the words that mean no value, so that `-`, `n/a` and `#N/A` load as NULL and nothing else does.
30. As a pipeline author, I want every value that does not fit reported by column, with a count and the first five, each by file, sheet and cell, so that I fix a month's file in one pass and not one run for each mistake.
31. As a pipeline author, I want the message to name the key that would have made a value fit, so that I know what to declare.
32. As a pipeline author, I want the file's name, the sheet's name or the row's number as a column when I declare one, so that I can trace a row to where it came from.
33. As a pipeline author, I want scoot to add no column I did not declare, so that my target is exactly the extract.

**CSV and Parquet**

34. As a pipeline author, I want a CSV read as text with nothing sniffed, so that a type is never guessed from the first rows.
35. As a pipeline author, I want a malformed CSV row to fail the run and name the file and the record, so that a bad export is never half loaded.
36. As a pipeline author, I want the CSV reader's settings to have fixed defaults, so that leaving one out is not a guess.
37. As a pipeline author, I want gzip and zstd files read by their ending, so that compression needs no key.
38. As a pipeline author, I want a Parquet file to load under the types the file states with no `columns:` at all, so that a typed file needs almost no declaration.
39. As a pipeline author, I want Parquet files of one run that differ in a column to fail, naming the column and two of the files, so that nothing is widened or dropped quietly.
40. As a pipeline author, I want a Parquet type with no SQL Server type refused by `plan`, naming the column, so that I leave it out knowingly.

**Workbooks**

41. As a pipeline author, I want to declare a workbook's table without a header row number, so that the declaration survives a title row being added.
42. As a pipeline author, I want a header over several merged rows read as one name for each column, so that a finance pack's header can be matched.
43. As a pipeline author, I want to give a header as a pattern or a list of names, so that `October 2026 / Units` and next month's header are one column.
44. As a pipeline author, I want to say which columns every row of data has, so that a title, a note or a subtotal is not loaded as a row.
45. As a pipeline author, I want a row that lacks those columns to fail the run unless a rule I declared drops it, so that a real sale with a blank cell is never lost without a word.
46. As a pipeline author, I want to drop rows by a text in any of their cells, so that a total row is dropped wherever its label sits this month.
47. As a pipeline author, I want to end the table at a text or at the first blank row, so that footnotes and stray sums below are not read.
48. As a pipeline author, I want a blank cell to take the value above it where I declare `fill_down`, so that a merged region label reaches every row.
49. As a pipeline author, I want a section heading above a block of rows, or a value beside a label above the table, as a column, so that what the layout says reaches the rows.
50. As a pipeline author, I want a sheet picked by name or pattern, and every matching sheet read where I ask, so that a renamed sheet or a sheet for each department loads.
51. As a pipeline author, I want to narrow the read to an Excel table, a named range or a range of columns, so that two tables on one sheet are two pipelines.
52. As a pipeline author, I want a text column to load a number as the sheet shows it, so that order number `0010441` keeps its leading noughts.
53. As a pipeline author, I want a formula's saved value read and a formula with no saved value to fail, so that a file never calculated is not loaded as blanks.
54. As a pipeline author, I want a password-protected workbook read with a password from an environment variable, so that a locked payroll file loads without the password in a file.
55. As a pipeline author, I want a damaged, cut-off or still-being-written workbook to fail the run and name the file and the sheet, so that nothing is read short.
56. As a pipeline author, I want hidden rows and columns loaded and the preview to say so, so that a filter someone left on does not lose rows.
57. As a pipeline author, I want a workbook of a few hundred thousand rows read in seconds and in little memory, so that a large ledger is an ordinary load.

**Seeing before loading**

58. As a pipeline author, I want `scoot preview` to go through a file row by row and say what became of each, so that I can see why a row was dropped or where the table ended before I load anything.
59. As a pipeline author, I want `preview` to show each value beside what it became, and every value that does not fit, so that I fix the declaration without a run.
60. As a pipeline author, I want `preview` for a CSV to show the file's header against my columns and the columns I do not load, so that a renamed header is seen at once.
61. As a pipeline author, I want `scoot suggest` to draft a workbook's declaration for me to check, so that I start from something and not from an empty file.
62. As a reviewer, I want `suggest` to write no file and its draft to fail `validate` as it stands, so that a guess is never committed unread.
63. As a reviewer, I want `plan` to show how many files were listed, matched and left out, and which a run would read and why, so that I can approve a change to a pattern knowing what it picks.
64. As a reviewer, I want `plan` to say what it fetched and why, so that its promise to read no row into a table is plain.
65. As a reviewer, I want `plan` to block where a run would fail on the listing alone, so that CI stops a bad pattern before the nightly run.

**Loading each file once**

66. As a pipeline author, I want `append` and `merge` to leave loaded files out with nothing declared, so that a nightly run loads only what is new.
67. As a pipeline author, I want a file that is only touched or copied again not to load twice, so that a modified time alone changes nothing.
68. As a pipeline author, I want a file changed under its name to stop an `append` before the target is touched, so that corrected rows are not added beside the old ones.
69. As a pipeline author, I want a `merge` to read a changed file again whole, so that a corrected file corrects its rows.
70. As a pipeline author, I want `group_replace` to read every file of a group when one of them is new or changed, so that a month delivered in two files is replaced whole.
71. As a pipeline author, I want to group by the file's name, so that a corrected file replaces exactly its own rows.
72. As a pipeline author, I want a merge to keep the newest row by a date in the file's name, so that an old file arriving late does not put old values back.
73. As an operator, I want the list of loaded files never cut short, so that a file from three years ago put back in the folder does not load twice.
74. As an operator, I want to list a pipeline's loaded files, so that I can answer "did that file load, and when?".
75. As an operator, I want to forget a file, so that the next run loads it again.
76. As an operator, I want to accept a broken file without loading it, so that one bad file does not stop its pipeline for ever.
77. As an operator, I want a warning when a full refresh or a group read again would lose the rows of files that are gone, with the number of files and rows, so that I can stop before they are lost.

**Running and watching**

78. As an on-call engineer, I want one log line for each data file read, with its rows and the rows dropped by each rule, so that I can see which file a count came from.
79. As an on-call engineer, I want the closing line to count new files, changed files and files read again with their group, so that I can see what a run did.
80. As an on-call engineer, I want `status` to show how many files a run matched, read and left out, and how many rows it dropped, so that an unusual night stands out.
81. As an on-call engineer, I want a lost connection retried and a file that changed while it was read to fail, so that a network blip is survived and a half-written file is not loaded.
82. As an on-call engineer, I want a killed run's fetched copies removed by the next run, so that the temp disk does not fill.
83. As a DAG author, I want `doctor` to connect to each file source, log in and list its root, and say which step failed, so that a container that cannot reach a server is found before the nightly run.
84. As a DAG author, I want a file pipeline to need nothing new from Airflow but its environment variables, so that the one thin DAG is unchanged.

**Building it**

85. As the owner, I want the Excel reader built in pieces, each a pull request with a named proof that I read before the next starts, so that I can watch the riskiest code closely.
86. As a maintainer, I want the reader compared cell by cell with a parser that shares none of its code, on real workbooks, so that a wrong value is found by a test and not by a user.
87. As a maintainer, I want speed floors for the Excel and CSV reads, so that a change that makes them much slower fails a measurement.

## Implementation Decisions

### 1. Scope, and what stands

- **In.** Four source kinds: `local`, `sftp`, `ftp`, `s3`. Three formats: CSV (gzip and zstd by the file's ending), Parquet, and Excel as `.xlsx` and `.xlsm`. All four strategies, `--full-refresh` and `--reread`. Three new commands: `scoot preview`, `scoot files` and `scoot suggest`.
- **Scoot only reads a file source.** It never writes, moves, archives or deletes a data file.
- **No extension.** The DuckDB scoot embeds installs and loads none (ADR 0007's standing rule, ADR 0020). Go fetches from every remote kind; DuckDB's built-in reader reads Parquet from disk; scoot reads a CSV file with a tokenizer of its own (ADR 0025 as amended) and a workbook with a format reader of its own.
- **The author declares and scoot does not guess.** This is the rule behind every choice below. The one place a guess is made is `scoot suggest`, once, for a person to check.
- **A file source has no source object,** as an SSAS source has none. A pipeline's source query gains a third form: the data files it picks and how it reads them.
- **Everything else stands:** the four stages, the load table, the apply paths, the target and run locks, run keys, declared checks, definition changes, the retention period, the exit codes and the one log stream. A file pipeline's extract is checked before writing as any extract is.
- **Design size for a workbook:** a few hundred thousand rows, about 100 MB.

### 2. The build order and its checkpoints

Settled by the owner. Each numbered piece is at least one ticket; the tickets are cut from this spec afterwards.

1. **The tracer.** A `local` file source, CSV, under `full`: the source file, the pipeline file's file form, the file pattern with name parts, file columns, the conversion of text (section 7), `validate`, `plan`, `preview` for CSV, the run record's new columns, and every switch over source kind that today falls through to SQL Server (section 24). It goes through every seam once.
2. **Loaded files.** The list in load state, `append`, `merge`, `group_replace`, changed files, `--reread`, `--full-refresh`, `scoot files`, and what `status` shows.
3. **Parquet.**
4. **Excel,** on `local`, in six pieces. **Each is a checkpoint: a pull request the owner reads, with its named proof, before the next piece starts.**

   | | Piece | Proof the pull request carries |
   |---|---|---|
   | E1 | The format reader, as a package behind one interface, alone | The generated fault workbooks, the cut-at-every-byte test and the random-change test, each read by the tokenizer and through `encoding/xml`, which must agree. Outside the pull-request suite: the real workbooks, cell by cell against the independent parser, with no difference |
   | E2 | The declared read (finding the sheet table), the conversion of stored values, and `preview` for a workbook | Every generated messy workbook gives its expected table or fails as its note says, except where a text column meets a number cell, which fails saying the number as shown is not built |
   | E3 | The number as shown | Those workbooks now pass: the order export's leading noughts among them. The renderer's table of cases. Where a case is in doubt, compared with Excel itself |
   | E4 | The speed floor | The design-size ledger from open to its last row in the extract table, measured, and the floor's figure set from it |
   | E5 | Decryption | The real encrypted workbooks decrypt to their stored hashes, the one from Excel for Mac included. Until this piece an encrypted workbook fails with a message that says it is encrypted and that scoot cannot yet open it |
   | E6 | `scoot suggest` | A draft and its preview for each generated workbook; the draft fails `validate` as it stands |

5. **The remote kinds:** the fetch (fetched copies, the disk check, retries, cancel), then `sftp`, then `s3`, then `ftp`.

- **A format or a kind that is not yet built is refused by `validate`,** naming it, so a half-built engine never reads a project it cannot run. *(Decided while assembling; see Further Notes.)*
- **The Excel format does not ship** until the comparison with the independent parser passes on every real file (ADR 0027).

### 3. The source file

A file source is declared in `sources/<name>.yaml` like any source. Its `type` is its kind. A key that belongs to another type is refused as an unknown key, as today. A file source is the same in every environment; an author who wants dev and prod to differ gives a key as a reference and sets the variable differently on each machine.

Every address key is a literal or a reference: `host`, `port`, `user`, `root`, `bucket`, `region`, `endpoint`.

```yaml
# sources/sales_share.yaml
type: local
root: /mnt/sales                       # absolute; a share is mounted by the operating system

# sources/supplier_drop.yaml
type: sftp
host: {env: DROP_HOST}
user: scoot
private_key: {env: DROP_PRIVATE_KEY}   # the key's text, not a path
host_key: ssh-ed25519 AAAAC3Nza...     # as ssh-keyscan prints it
root: /outbound

# sources/archive.yaml
type: s3
bucket: example-archive
root: exports/daily                    # optional: a folder in the bucket
region: eu-west-2
access_key_id: {env: ARCHIVE_KEY_ID}
secret_access_key: {env: ARCHIVE_SECRET}
```

| Kind | Keys |
|---|---|
| `local` | `root`, required, an absolute path |
| `sftp` | `host`; `port` (22); `user`; `root`, required. Exactly one login: `password`, or `private_key` with an optional `private_key_passphrase`. Exactly one of `host_key` (one key or a list), `known_hosts` (a path) or `trust_host_key: true` |
| `ftp` | `host`; `port` (21, or 990 under `encrypt: implicit`); `user`; `password`; `root`, required. `encrypt`: `explicit` (the default), `implicit` or `disable`. Passive mode only. An anonymous server is `user: anonymous` with any password |
| `s3` | `bucket`, required; `root`, optional; `region`, **required always**; `endpoint`, the URL of an S3-compatible store, whose scheme says whether the connection is encrypted; `path_style` (`false`), never guessed; `access_key_id`, `secret_access_key`, optional `session_token` |

- **Certificates,** for `ftp` under TLS and `s3` over HTTPS: `trust_server_certificate`, `host_name_in_certificate`, `certificate` and `tls_min`, with ADR 0017's meanings. Refused under `encrypt: disable` or an `http://` endpoint.
- **The secrets** are `password`, `private_key`, `private_key_passphrase`, `secret_access_key` and `session_token`. Each must be a reference; a literal is refused. `access_key_id` is treated as `user` is and may be printed.
- **Redaction is widened** from `password` keys to every secret above, and to a pipeline's `excel.password` (section 10). A private key's whole text and each line of it are scrubbed. `doctor`'s `short_password` warning covers every secret.
- **No key for a time limit or for retries.** Reaching the host and logging in is given 30 seconds. The rest is section 13.

**What scoot sets itself, on every connection** (ADR 0028 as amended; each was **run** against a container):

- **`sftp`:** the host key algorithms asked of the server are taken from the keys given, for `host_key` and `known_hosts` alike. Without this a correctly pinned ed25519 key is refused, because the server presents its RSA key. When the host key does not match, the error gives the key the server presented and its type.
- **`ftp` under TLS:** a TLS session cache, a server name (from `host_name_in_certificate`, else `host`) even under `trust_server_certificate: true`, and one TLS configuration for the control and the data connections. Without them a server that demands session reuse refuses every listing. Data connections are encrypted whenever the control connection is.
- **`s3`:** static credentials only, through `aws-sdk-go-v2`, with no default configuration loaded, so no profile, variable or role is read. Scoot switches response checksum validation on (`WhenSupported`) itself, because that default lives in the configuration loader it does not call; without it, bytes changed under a stored checksum passed with no error. The SDK's warning on every multipart read is kept out of the run log. `feature/s3/manager` is deprecated and is not used: a plain get, written to disk with the hash taken on the way, does what section 13 asks.

**Traps for the build** (each **run**):

- With `MLSD`, an FTP listing includes `.` and `..`: keep only file entries. An FTP listing line that cannot be parsed fails the run; the library drops such lines in silence, so scoot must check.
- A server with TLS off answers `AUTH TLS` with a bare `530`. `doctor` names the step: the server refused `AUTH TLS`.
- A lost SFTP connection wraps `io.EOF`. No code may take `errors.Is(err, io.EOF)` to mean the end of a file.
- A private key flattened to one line does not parse. The message says the key's line breaks were lost, not only that no key was found. An encrypted key with no passphrase is told apart and named.
- Some S3-compatible stores give a listing's time to the millisecond and `HeadObject`'s to the second. Scoot compares a file's size and time only between two listings, never a listing with another call.

### 4. The pipeline file

A pipeline that reads data files gives `files:` and `format:`, and neither `table`, `query` nor `query_file`. Exactly one of the four ways to say what is read is given.

```yaml
# pipelines/sales/branch_sales.yaml
source: sales_share
files: 2026/branch-sales-{month}.xlsx     # the file pattern, under the root
format: excel                             # csv, parquet or excel: compulsory, never taken from the file's ending

excel:
  sheet: Sales ???-??
  header_rows: 2
  every_row_has: [order_no, units]
  drop_rows: [Total *]
  ends_at: All shops
  null_words: ["-", "#N/A"]

columns:                                  # the whole table
  month: {type: date, format: yyyy-MM}    # the name part, given a type
  shop: {type: nvarchar(60), heading_in: order_no, like: Shop *}
  order_no: nvarchar(20)
  order_date: {type: date, formats: [d/M/yyyy]}
  units: int
  net_sales: {type: "decimal(18,2)", thousands_mark: ",", header: ["* 20?? / Net (£)", "* 20?? / Net Sales"]}
  source_file: {from: file_name}

target: stg.branch_sales
strategy: group_replace
group_by: [month]
```

| Key | Meaning |
|---|---|
| `files` | The file pattern (section 5). A plain path picks one file |
| `except` | A list of patterns without name parts. A data file that fits one is not a matching file |
| `format` | `csv`, `parquet` or `excel`. Compulsory |
| `no_files` | `ok`: no matching file is a success that changes nothing |
| `settled_for` | A settling time, such as `15m` |
| `csv`, `excel` | The format's own keys (sections 8 and 10). A block that belongs to another format is refused. Parquet has none |
| `columns` | Every column loaded (section 7) |

- **Refused on a file pipeline:** `chunks`, `window`, and a `watermark` under `append`.
- **`excel.password` is the first secret in a pipeline file.** It is a reference only; `validate` lists its variable with the others, `doctor`'s `env_var_set` checks it, and the redactor covers it.
- **The fingerprint of the declaration** hashes the pipeline file, which holds the whole declaration of a file pipeline. Its method does not change.
- **The JSON Schemas** are generated for the four new source types and the new pipeline keys, as today.

### 5. Picking files (ADR 0023)

- **The pattern is matched against the whole name under the root,** with `/` between folders on every kind, and case counts. A listed name that fits only when case is ignored is not read, and `plan` and the run warn (`file_name_case`), but not where the wider listing made for that warning failed and scoot listed from the pattern's own start instead (#464). A backslash is a character of a name, on Windows too: where files would fit the pattern with each backslash read as `/`, `plan` and the run warn (`file_pattern_backslash`). `*` is any run of characters within one folder, `?` one character, `**` any number of folders, and `~` before one of these makes it literal. No character classes, no alternatives, no regular expressions, and one pattern, not a list.
- **A name part,** `{month}`, matches as `*` does but takes at least one character. It may sit in a folder's name. Its matched text is a value, known from the listing before anything is fetched.
- **A name that fits in more than one way, with a name part involved, fails** the pipeline run and the plan, naming the data file and two of the readings. Scoot picks neither the shortest nor the longest.
- **A name part whose text does not fit its column's type** is still on a matching file, and fails before anything is fetched, naming the file and the text. The check covers every matching file, loaded files included.
- **A name the list of loaded files cannot hold fails** the pipeline run before anything is read, and blocks the plan (`invalid_file_name`): a matching file whose name under the root is over 450 characters, ends in a space, or is not valid UTF-8. The way out is to rename the file or leave it out with `except`.
- **A wildcard never matches a name or folder that starts with `.` or `~$`.** A pattern that writes those characters out picks such a file.
- **Listing.** Scoot lists from the part of the pattern before its first wildcard or name part and matches the rest itself. No listing is capped.
- **Order.** Data files are read in the order of their names, byte by byte. No strategy needs an order.
- **No matching file fails the pipeline run,** saying how many names were listed under what, unless `no_files: ok`. A root or folder that cannot be listed fails whatever is declared, and so does a folder the pattern names before its first wildcard or name part that is not there (`source_metadata_failed`). An `s3` source has only names and cannot tell such a folder from an empty one. An empty file set, with files matching, succeeds and changes nothing.
- **A settling time** leaves a matching file out of the file set until it has gone unmodified that long, by the clock of the machine the run is on, under every strategy, `full` included. If every match is too young the run succeeds and changes nothing. Under `group_replace` a new file still settling is no reason to read its group: a group read for another file is read without it, and again once it settles. Against an `ftp` server whose listing times have no zone (one without `MLSD`), the run fails and says the age cannot be told. On `s3` it only delays the load, since a listed object is finished.
- **A loaded file still settling holds what a run would replace,** since its rows would leave the target and its bytes may not all be there: its whole group under `group_replace`, and the whole target under `full` and in a full refresh. No file of what is held is read, the new and changed files wait with it, the target and the list stay as they are, and the run succeeds. `plan` and the run warn (`held_while_settling`). A run reads what was held once the files have settled. A target that was dropped is held by nothing.
- **A sheet pattern takes name parts too** (section 10). One name is used in `files:` or in the sheet pattern, not both.
- **`validate` refuses** a pattern that starts with `/` or holds `..`, two name parts of one name, two name parts with nothing between them, and a name part in `except:`.
- **Not established:** what the check for two readings costs on a listing of many thousand names.

### 6. File columns (ADR 0024)

A file column takes its value from the data file or the sheet a row came from, not from the row's cells. There are four, declared the same way for every format, and scoot adds none that is not declared. Scoot puts no run, load-time, hash or modified-time column on target rows.

| File column | Declared by | Type | Notes |
|---|---|---|---|
| A name part | Writing `{month}` in the file pattern or the sheet pattern. No further line is needed | `nvarchar(450)`, exactly as matched, unless `columns:` gives a type under its name | May be text, a whole number (digits only, leading zeros allowed) or a date (one `format:`; no day gives the first of the month, no month 1 January) |
| The file's name | `{from: file_name}` | `nvarchar(450)`; any text type | The whole name under the root, with `/` between folders, exactly as the list of loaded files records it. A longer name fails the check before writing |
| The sheet's name | `{from: sheet_name}` | `nvarchar(31)`; any text type | Excel only |
| The row's number | `{from: row_number}` | `int`; or `bigint` | The sheet's row number in a workbook. In CSV and Parquet the record's position from 1, the header not counted |

A `from:` entry takes `type:` and `nullable:` and nothing else.

| File column | `group_by` | `key` | `watermark` | `clustered_index` |
|---|---|---|---|---|
| Name part in `files:` | yes, and it decides which files are read | yes | yes, if a date or number | yes |
| `file_name` | yes, and it decides which files are read | yes | no | yes |
| Name part in the sheet pattern, `sheet_name` | yes, as an ordinary column | yes | name part only, if a date or number | yes |
| `row_number` | no | yes | no | yes |

- **Position in the target definition:** the data's columns as listed, then name parts in pattern order, then the `from:` columns as listed.
- **Nullable unless the entry says `nullable: false`.** One added to a pipeline later is NULL on the rows of loaded files, as any new column is.
- **A file column's name must not be a column of the data.** `validate` refuses where it can tell, and the run fails otherwise.
- **No file column may be named in a rule about a sheet's rows** (`every_row_has`, `drop_rows` and the rest): those look at cells.
- **`key: [source_file, source_row]` under `merge` is allowed** for a file with no key of its own. A changed file then replaces its rows by position, and rows it no longer has stay. The docs say so and point to `group_replace` by the file's name.
- **A changed pattern or format** changes the value for data files read from then on. Rows of loaded files keep theirs until a reread.
- **A CSV row number is scoot's own count of the records,** made by the tokenizer that reads them (ADR 0025 as amended), and is the same however many goroutines read the file. Each file is numbered on its own. Parquet's built-in row number counts from 0, so scoot adds 1.

### 7. Columns, types and the conversion (ADRs 0025, 0026)

**For every format the columns listed are the whole table.** A column of the data that is not listed is not loaded. A listed column the data lacks fails the pipeline run and names the data file, unless the entry is `optional`, which gives NULL. The only entries the data need not hold are file columns. Every column is nullable unless its entry says `nullable: false`.

An entry is a type alone, `units: int`, or a map. *(The short form is the declaration prototype's.)*

| Key on a column | For | Meaning |
|---|---|---|
| `type`, `nullable` | every format | A SQL Server type as in T-SQL, from the fixed list a database pipeline uses. Compulsory for CSV and Excel; may be left off for Parquet |
| `optional` | every format | The data may lack the column, which is then NULL |
| `header` | CSV, Excel | The header's text, a pattern, or a list of either, where the column's name does not match it |
| `column` | CSV, Excel | A position: a number for CSV, a letter for Excel. With `header:`, both must hold. Alone, it reads a column with no header |
| `from`, `format` | file columns | Section 6 |
| `fill_down`, `heading_in` with `like`, `right_of` | Excel | Section 10 |
| `decimal_mark`, `thousands_mark`, `negative`, `symbols`, `percent`, `duration` | a number | Below |
| `formats`, `serials`, `short_date` | a date or time; `short_date` a text column of a workbook | Below |
| `yes`, `no` | `bit` | Lists that replace the whole set; given together |

**A name matches its header** but for case, spaces, line breaks, `-` and `/`. Any other header is written out as `header:`. Its wildcards are Excel's: `*`, `?`, and `~` before either. The rule is the same for a CSV header and an Excel one.

**The type's family says what is taken from a value that arrives as text, and from an Excel cell's stored value.** The full rules are ADR 0026's; this is their outline.

| Family | Types | Taken with nothing more declared |
|---|---|---|
| Text | `char`, `varchar`, `nchar`, `nvarchar` | The text. From a number cell, the number as shown (section 12) |
| A number | the integer types, `decimal`, `numeric`, `money`, `smallmoney`, `float`, `real` | Digits, a leading `-` or `+`, one `.`, an exponent. An integer type takes only a whole value. A narrower scale rounds half away from zero |
| A date or time | `date`, `datetime2(n)`, `datetime`, `smalldatetime`, `time(n)` | ISO text, a closing `Z` allowed. A stored number is a date serial, in the workbook's date system |
| Yes or no | `bit` | `true`/`false`, `yes`/`no`, `y`/`n`, `1`/`0`, whatever the case, and Excel's boolean cell |
| | `uniqueidentifier` | Text in the form `8-4-4-4-12` |

`binary` and `varbinary` are refused for a CSV or Excel column.

- **Everything else needs a key:** `decimal_mark`, `thousands_mark` (groups of three only), `negative: [brackets, trailing_minus]`, `symbols`, `percent: true` (takes `15%` as 0.15, and still `0.15`), `duration: hours` (or `minutes`, `seconds`, `days`), and `formats:`, a list in the letters of T-SQL's `FORMAT()`.
- **A value that fits two formats with different results fails.** The order of the list never decides. ISO text is taken beside declared `formats:` and counts under this rule.
- **`decimal_mark`, `thousands_mark`, `negative`, `symbols` and `formats` may be given once in the `csv:` or `excel:` block, and `short_date` may be given once in the `excel:` block alone (ADR 0029).** A column's own key replaces the block's and does not add to it.
- **A null word is matched before anything else,** for every type, trimmed and ignoring case. A stored number is matched by its stored value in plain digits, never as shown. A null word cannot be empty text.
- **Nothing is NULL but** a null word, a cell that is not there, an unquoted empty CSV value, and empty text or spaces in a column that is not text.
- **The conversion is one piece of Go code for every format,** so a CSV field and an Excel cell of text cannot be read by two sets of rules. It is tested as a table of cases (Testing Decisions).

**A value that does not fit fails the pipeline run with the target untouched.** Scoot converts every column of the whole file set before it fails, then reports for each column how many values did not fit and the first five in file order. Each is named by data file, sheet and cell, or by record number in a CSV file, with the value, the declared type and the reason. Where a key would have made the value fit, found by trying it, the message names the key:

```
net_sales: 3 values do not fit decimal(18,2). branch-sales-2026-11.xlsx, sheet "Sales Nov-26", H42: "1,204.50" has a thousands mark; declare thousands_mark.
```

The checks scoot already makes before it writes (lengths, NULLs in `nullable: false` columns, ranges) follow the conversion and name the cell in the same way.

### 8. CSV (ADR 0025)

- **`columns:` is compulsory and every entry gives a type.**
- **Every field is read as text by a tokenizer of scoot's own, with nothing sniffed,** and scoot converts each column itself (section 7). Each data file is matched to the list by its own header, so the order of columns may differ from file to file and nothing compares the files with each other.
- **The `csv:` block,** each key with a fixed default:

  | Key | Default | Notes |
  |---|---|---|
  | `delimiter` | `,` | One character; `tab` as a word |
  | `quote` | `"` | `none` allowed |
  | `escape` | the quote, doubled | |
  | `header_rows` | `1` | `0` reads by position, each column then `column: 3`. No header over several rows |
  | `skip_rows` | `0` | Lines above the header |
  | `encoding` | `utf-8` | `utf-16`, `latin-1` and `windows-1252` besides; any other is refused. Latin-1 is strict: a byte from `0x80` to `0x9f` fails, and the message names `windows-1252`, which fails on the five bytes it gives no character to |
  | `null_words` | none | |

  Compression goes by the file's ending (`.gz`, `.zst`). There is no comment character, no line-length key and no `trim` key.
- **A malformed row always fails the run,** before the target is touched, naming the data file and the record, counted as a `row_number` column counts it: too many or too few fields, an unterminated quote, a byte that is not in the encoding. No key drops, pads or sets aside such a row.
- **Spaces are kept.** Text lands as written; a number, a date or a yes or no ignores the spaces around it. Excel text is trimmed, so the two formats differ here on purpose.
- **An empty value with no quotes is NULL.** A quoted empty value, or a field of spaces only, is empty text in a text column and NULL in any other.
- **Odd but readable files.** A UTF-8 byte-order mark is dropped. LF and CRLF are both read; a file that mixes them fails by name. A line break or delimiter inside quotes is part of the value. A blank line is passed over. Empty fields beyond the last header are passed over, and a non-empty one fails. `utf-16` means little-endian or a file with a byte-order mark; a big-endian file with none is refused.
- **No rows, or no bytes.** A header and no rows is a good file of zero rows, recorded as loaded. Zero bytes fails by name, except under `header_rows: 0`, where it is a good file of zero rows.
- **Two columns of one name.** Listing the name fails unless the entry also gives `column:`, and then both must hold. One not listed is passed over.
- **A file is read once** (ADR 0025 as amended). Its header is found by name in the same read, a record is named by scoot's own count, and the declared types are cast from a filled table. DuckDB's `read_csv` is not called for a pipeline's rows.
- **A half-written CSV that ends at the end of a line reads without error,** which only a settling time or the changed-file rule can catch.

### 9. Parquet (ADR 0025)

- **A Parquet file's types are the file's.** `columns:` may be left out, and every column then loads under the type the file states. Where it is given it is the whole table, and an entry may leave `type:` off. A `type:` is a column override: the file's own typed value is converted as a database pipeline's is, not by section 7's rules for text.
- **Types where none is given:**

  | In the file | Lands as |
  |---|---|
  | BOOLEAN | `bit` |
  | INT8, INT16 / INT32 / INT64 | `smallint` / `int` / `bigint` |
  | UINT8 / UINT16 / UINT32 / UINT64 | `tinyint` / `int` / `bigint` / `decimal(20,0)` |
  | FLOAT, FLOAT16 / DOUBLE | `real` / `float` |
  | DECIMAL(p,s) up to 38 digits | `decimal(p,s)` |
  | DATE | `date` |
  | TIME | `time(6)`, or `time(7)` from nanoseconds |
  | TIMESTAMP, no zone | `datetime2(3)`, `(6)` or `(7)` by its unit; INT96 as `(6)` |
  | TIMESTAMP, adjusted to UTC | `datetimeoffset` of the same precision, at `+00:00` |
  | STRING, ENUM, JSON | `nvarchar(4000)` with `unknown_string_length` |
  | Bytes | `varbinary(8000)` with the same warning; `binary(n)` for a fixed length |
  | UUID | `uniqueidentifier` |

- **Refused by `plan` and `run`** (`refused_type`), naming the column, until `columns:` leaves it out: a list, a struct, a map, an interval, a time adjusted to UTC, and a decimal of more than 38 digits. A file with a BSON column cannot be read at all and fails by name. A nanosecond value finer than 100 ns is cut to 100 ns and does not fail.
- **The files of one file set are compared with each other by column name,** order free, from their footers, before any row is read. A column some lack, or whose type differs, fails the pipeline run (`files_differ`), naming the column and two of the files, unless `columns:` lists it as `optional` or gives it a `type:`. Nothing is widened quietly.
- **The file's REQUIRED mark is ignored.** Two columns of one name fail if the name would be loaded.
- **Scoot sets its DuckDB's time zone to UTC for the read.**
- **Files written by pyarrow and pandas** were loaded once, by hand, with the right types and values (#412); no test holds it. **Files written by Spark 4.3.0** are test data and are read in the tests with the right types and values (#434).

### 10. Excel: the declaration

A pipeline reads one **sheet table** from each sheet it picks. `excel:` says which sheet and which rows count; `columns:` says where each column comes from. Agreed on the declaration prototype (**run** on the generated workbooks: each gave its expected table or failed as it should, in one to six lines under `excel:`).

**The `excel:` block**

| Key | Meaning |
|---|---|
| `sheet` | A name or pattern that must match exactly one sheet. With neither `sheet` nor `sheets`, the workbook must hold exactly one sheet a pipeline can read, and hidden sheets are not counted; where every such sheet is hidden, there must be one |
| `sheets` | A pattern; every matching sheet is read. It may hold name parts: `sheets: Sales {month}` |
| `excel_table`, `named_range`, `range` | Narrow where scoot looks: an Excel table by name, a named range, or an address such as `B:J`. A range says where to look, not what is a row of data |
| `password` | `{env: NAME}`, for an encrypted workbook |
| `header_rows` | How many rows deep the header is (`1`). Deeper headers are joined `top / bottom`, a merged cell counting for every column it covers. `0` reads a sheet with no header, every column then by letter |
| `every_row_has` | Compulsory. The columns every row of data holds |
| `drop_rows` | A list of texts. A row with a cell that reads like one is dropped |
| `ends_at` | A text. The row that holds it, and all below, are not read. Not found: the run fails |
| `ends_at_blank_row` | `true`: the table ends at the first blank row below a row of data, a row where every listed column is blank: a note in another column does not keep the table going |
| `null_words` | A list. It takes Excel's errors too: `"#N/A"` |
| `decimal_mark`, `thousands_mark`, `negative`, `symbols`, `formats`, `short_date` | Section 7, once for the pipeline |

- **Patterns** for sheets, headers, `drop_rows`, `ends_at` and `like` use Excel's wildcards: `*`, `?`, and `~` before either. A sheet pattern passes over hidden sheets; an exact name does not. A chart sheet or macro sheet is passed over by a pattern, and naming one fails as "not a sheet a pipeline can read".
- **The texts of `drop_rows`, `ends_at`, `like` and `right_of`** are matched against a cell of text, and against an error cell and a boolean cell as shown (`#N/A`, `TRUE`). They are not matched against a number or a date, which is not read as shown for it.
- **Every data file of the file set must satisfy the sheet rule on its own.** One with no matching sheet fails the run and is named.

**Finding the sheet table**

- **The header is the row,** or the `header_rows` rows, that holds every listed column that is not `optional`. No row number is declared. A lost column fails, by name.
- **Rows below the header are data** until the table ends: at `ends_at`, at a blank row under `ends_at_blank_row`, or at the end of the sheet or range.
- **A row without the columns of `every_row_has` fails the run** unless `drop_rows` drops it. The error gives only the row's number and the missing column, so a whole row never reaches a log.
- **Dropped without being listed:** blank rows, repeats of the header, the section headings a `heading_in` column declares, and the totals row of an Excel table, which the workbook itself marks. That last is counted under the rule `totals_row`, and is known under `excel_table` alone: the same cells read by `range` or `named_range` have no totals row, since nothing says which row is one.
- **Hidden and filtered-out rows and columns are loaded,** and `preview` says so.
- **A blank cell** is one that is not there, or that holds empty text or only spaces. For a blank row, `ends_at_blank_row`, `fill_down` and `every_row_has`, all three are blank.

**Columns that do not come from one cell of the row**

| Key | Meaning |
|---|---|
| `fill_down: true` | A blank cell takes the value above it. A new value in a column clears those filled down to its right |
| `heading_in: <column>`, with `like:` | The section heading above a block of rows: a row whose only text sits in that column and reads like the pattern. Its text is the column's value for every row under it. With no `like`, every row with text in that one cell alone is a heading, a row of data that lost its other cells too: it is counted as one, and `every_row_has` is never asked of it |
| `right_of: "<label>"` | The value of the first filled cell to the right of a label above the table, in the label's row |

**Cells**

- **Text is read as shown and trimmed; numbers and dates as stored.** A text column over a number cell loads the number as shown (section 12).
- **A formula gives its saved value** and is never recalculated. One with no saved value fails, whatever the column's type.
- **An error cell fails in every column** unless its text is a null word.
- **As a value,** a cell that is not there is NULL whatever the column's type; a cell of empty text or of spaces is empty text in a text column and NULL in any other.

**Several tables on one sheet** are several pipelines, each with its own `range`. **Not designed:** a table that carries on to a second sheet, and one record over two rows.

### 11. Excel: the format reader (ADR 0027)

Scoot reads `.xlsx` and `.xlsm` with Go code of its own, from the zip to the cell. excelize is not in the binary and scoot's `go.mod` never names it. `.xls` and `.xlsb` fail by name.

- **One interface.** The reader is a package behind one interface and is proved alone (E1). For each cell it gives the stored value, the kind (number, text, boolean, error, blank, or a formula with no saved value), the number format, and the address; for the workbook, the date system, the sheets with their names, kinds and whether each is hidden, defined names, Excel tables, merged cells, and hidden rows and columns.
- **What scoot owns:** the container on `archive/zip`, with the workbook part found through the package's relationships and part names matched whatever their case; the workbook's parts, shared strings held in memory; the sheet's cells, through a tokenizer written by hand that sits behind one seam, with a reading through `encoding/xml` kept in the tests only; decryption of the standard and agile schemes, held in memory and never written to disk, its rows included where the pipeline declares `excel.password` (below); and the number as shown.
- **Nothing is read short and nothing is skipped.** A zip entry whose checksum does not match, a sheet that ends early, XML the tokenizer cannot follow, a cell whose attributes will not parse and a shared string index past the end of the table each fail the pipeline run. A zip entry's checksum is known only at its end, so there is no first pass over the parts: the failure fails the statement that fills the extract table, which leaves no extract table (ADR 0015).
- **What a spreadsheet writer does not write is refused:** two zip entries of one name, a row or cell out of order or twice, a cell whose reference names another row, a boolean cell that holds anything but `1`, `0`, `true` or `false`, a number cell that holds no number, a DOCTYPE, and any encoding but UTF-8. A rule is relaxed only for a real workbook from a real writer, with a generated workbook beside it.
- **Every part scoot uses is read to its end, and a part that is named and not there fails.**
- **Merged cells stand after the rows in a sheet part.** A read that needs them to find its header passes over the sheet once more first, and fails if the second pass finds other merges. (**Run:** 1.3 s on a 400,000-row sheet.)
- **Limits.** A workbook that unpacks past a fixed limit is refused with the limit and the size found: one limit on the shared strings' total size, one on a sheet part's unpacked size. **Set in the build,** at E1, well above the design size. No key raises them at first.
- **Strict Open XML is read.** An `.xlsm` workbook is read and its macros are never opened.
- **Decryption (E5).** With no password declared, scoot tries the fixed password under which Excel encrypts a workbook that opens without a prompt. An encrypted workbook is told from its first bytes, without its password. A declared password that does not open a workbook is followed by the fixed one: scoot tries that password second, so a file set under one `password` may hold such a workbook. An encrypted workbook of design size holds about twice its size in memory (**run**).
- **Where a pipeline declares `excel.password`, no row of it is written to disk by scoot** (the owner's decision, 28 December 2026). It is run, previewed and drafted on a DuckDB of its own with no temp directory, and an INFO line of the run says so. The cost: its rows must fit in memory with the load, so a pipeline run that would have spilled fails and names `SCOOT_MEMORY_LIMIT`. A fetched copy is still written under `SCOOT_TEMP_DIR`, and is still encrypted. What the operating system writes to its swap or in a core dump is outside scoot. A workbook that opens with Excel's fixed password under a pipeline that declares none is read as any other, and its rows may spill.
- **Messages.** Every reader failure names the data file, the part and the cell or row, and says the sheet's name beside the part's, since a part name means nothing to an author. These are told apart, each with its own sentence:

  | Case | Sentences |
  |---|---|
  | Encrypted | No password declared; the declared password does not open it; a scheme scoot does not read, named; a damaged file, with the place |
  | Not a workbook | The file is empty; it begins as a web page does; it does not begin as a zip file does; the zip has no directory, so it is cut short |
  | Over a limit | The limit and the size found |
  | A sheet that cannot be read | A chart sheet or macro sheet named outright |

- **To carry from the research into E1:** an empty shared string must not shift every later one; a shared string table cut short is refused; a hostile count must not panic; a column reference of 40 letters must not give a negative column. A faster inflate and a window with no copies are cheap gains. Tokenizing blocks of rows on several goroutines is left out, and the tokenizer is shaped to allow it later.
- **The prototype** (branch `prototype/workbook-reader`, never merged) is the starting point: about 6,800 lines of Go. It agreed with the independent parser on every cell of 549 workbooks, failed on a sheet cut at every byte, and read and converted 400,000 rows by 30 columns in about 7.5 s on one core in 7 MB (**run**).

### 12. Excel: the number as shown (ADRs 0027, 0029)

A text column loads the number as shown from a cell that holds a number, and scoot renders it itself (E3), one fixed way wherever the run is.

- **A format is rendered as its code is written,** with `.` and `,` as the code has them and month names in English.
- **General shows the stored value in plain digits,** at 15 significant digits, whatever the column's width.
- **A format that says "the system's date" and no more fails in a text column,** naming the cell: built-in formats 14 and 22 and the tags `[$-F800]` and `[$-F400]`. `short_date:`, in `FORMAT()` letters, says how 14 is shown; 22 is that date, a space and `H:mm`. The two tags stay refused. The message says that a `date` column takes the cell whatever its format.
- **Padding and fill show nothing,** and the result is trimmed. A format that hides the value lands empty text.
- **What the renderer cannot do exactly fails,** naming the cell and the format: a fraction, a `[DBNum]` format, an era year, a month name under a tag that is not English, and built-in formats with no code in every language.
- **Only a number is shown through its format.** A text cell lands its stored text.
- **Not established:** what Excel itself shows for any format. E3 compares the renderer with Excel where a case is in doubt.

### 13. Reaching the files (ADR 0020)

- **One driver interface for the file source kinds:** list the names under a prefix, each with its size, modified time and, on S3, its ETag; and fetch one file. `local` lists and opens by path. This is the seam the kinds are tested at.
- **A `local` data file is read where it is.** For the three remote kinds scoot fetches each data file whole to a **fetched copy**, and the format reader reads the copy.
- **The whole file set is fetched before any of it is read.**
- **Fetched copies are kept in a folder of the run's own under `SCOOT_TEMP_DIR`,** readable by scoot's account alone. Before it fetches, scoot adds up the listed sizes and fails if they exceed the free space, giving both numbers. There is no setting for how much disk a run may use.
- **Each pipeline run fetches its own copies.** They are deleted as soon as the extract table is filled, and when the pipeline run fails or is cancelled. No option keeps them. Each folder holds a lock the system releases when its process ends, and the next run that fetches removes the folders nobody holds.
- **Scoot takes the SHA-256 of every data file a run reads,** a `local` one included: a fetched file as it arrives, a `local` file in one more read.
- **A data file that changes while it is read fails the pipeline run,** naming the file, before the target is touched, and is not retried. For a remote file the bytes received must match the listed size, and size and modified time must be the same after the fetch; on S3 the fetch asks for the ETag that was listed. Where fewer bytes arrived than were listed, the message says that the file changed or its transfer was cut short, since a server may say that a cut transfer was whole (#456): running again cures both. For a `local` file, size and modified time are compared from before the hash to after the read.
- **A lost connection is retried:** up to three attempts a file, each on a new connection and from the first byte. A minute with no bytes counts as a lost connection. The first listing of a source is tried again in the same way, and a connection that has died is not reused, in `plan` too (#451). The FTP driver asks `SIZE` before `RETR` and takes fewer bytes than that for a lost connection; a server without `SIZE` stays as it was, and a file that really shrank is fetched up to three times before it fails as changed (#456). A login the source refuses is tried once in a run. Neither number is a setting.
- **Cancel is the context alone.** The SFTP and FTP libraries take no context for a fetch, so scoot closes the connection under them.
- **On Windows the folder has the permissions of the folder it is in,** `SCOOT_TEMP_DIR`: scoot sets none of its own there, so only on Linux is it readable by scoot's account alone.
- **The folder's lock is tested on Linux and on Windows,** a killed process included. **Not established:** the lock on a network file system.

### 14. Loaded files (ADR 0021)

- **The name says which file it is, the SHA-256 whether it changed.** The name is the path relative to the root, compared exactly, case included. The listing (size, modified time, and the ETag on S3) only saves a fetch: a matching file whose name is recorded and whose listing has not moved is a loaded file. One whose listing has moved is fetched and hashed; the same hash updates the recorded listing and loads nothing, and another makes it a **changed file**.
- **The list is load state:** a row for each data file a target's rows came from, written in the commit that changes the target, never pruned, outside the retention period, kept under every strategy and replaced by each `full` run. Section 23 has its table.
- **A file replaced with the same size, modified time and ETag is not noticed.**
- **A new name with content already loaded is a new file** and is loaded. `append` warns with both names (`same_content_loaded`), unless the file has no rows. Two new files of one run with the same content are both loaded and warned of in the same way.
- **A loaded file gone from the source** changes nothing and warns of nothing. Its rows and its record stay.
- **A target that was dropped is loaded again.** Where the target's table is not there and the list holds a file that a run loaded, the rows the list speaks of went with the table. A run under any strategy then reads every matching file, loaded or accepted, and the files it reads become the list. `plan` and the run warn first, with the loaded files that no longer match and the rows that will not come back (`loaded_files_without_target`). A list of accepted files alone is no sign of a dropped table, since a file may be accepted before anything is loaded.

**Which changed settings stop a run.** A load state document beside the list records the source's kind and address down to the root, and a hash of how the files are read (the format, its block and `columns:`). The address is one, and no sentence, since it is compared as text: `HOST:PORT` for `sftp` and `ftp`; for `s3`, `s3://BUCKET` in S3 itself and `HOST:PORT/BUCKET` at an `endpoint`, with the port where the endpoint writes one; and nothing for `local`. The scheme of an endpoint and the region are not in it.

| Changed | What happens |
|---|---|
| The file pattern, or the source's name alone | Nothing |
| Kind, host or root | Warns once (`root_moved`) and hashes every matching file instead of trusting the listing. Same name and hash: still a loaded file. Under `append`, a new name with loaded content stops the run (`loaded_file_renamed`) |
| How files are read | Warns once (`reading_changed`): loaded files keep the rows they were read with |
| Strategy or merge key | Stops, as today |

**When the list cannot be used**

| | `append` | `merge` |
|---|---|---|
| Missing (the target has loaded rows and no list) | Stops (`loaded_files_missing`). `scoot files accept` with what the target already holds, or `--full-refresh` | Reads every matching file and warns (`loaded_files_missing`) |
| Damaged | Stops (`load_state_damaged`). `--full-refresh` | Stops (`load_state_damaged`). `--reread` |

### 15. Strategies (ADRs 0021, 0022)

| Strategy | The file set | Notes |
|---|---|---|
| `full` | Every matching file | Rewrites the list |
| `append` | Matching files that are not loaded files, and changed files whose record shows 0 rows and `accepted: false`, read as new (#514) | Any other changed file, an accepted one included, fails the pipeline run before the target is touched (`changed_file`), naming the files; nothing else of the set loads |
| `merge` | Matching files that are not loaded files, and changed files, read again whole | The closing line counts changed files apart |
| `group_replace` | Whole groups: every matching file that shares its grouping values from the file's name with a file that is not loaded, or with a changed file | With no grouping column from the file's name, every matching file is one group: all are read when one is new or changed, none when nothing has moved |

- **Grouping values from the file** are name parts of `files:` and a `file_name` column. Grouping by the file's name is the finest case: a corrected file replaces exactly its own rows.
- **A group is held while a loaded file of it is still settling,** and the whole target where a run would replace every row (`held_while_settling`, section 5).
- **A file gone from the source leaves its group when the group is read again.** Its rows stay while nothing new arrives for the group. When something does, the group becomes the files that match now, the gone file's record is removed in the same commit, and `plan` and `run` warn first with the number of such files and of rows that will not come back (`loaded_files_gone`).
- **A file that gives no row takes the rows of its old bytes out** where every grouping column comes from the file's name (the owner's decision after #407). A group replace deletes the groups of every file it reads, whether or not the file gave a row, in the commit that replaces the groups and records the files. The server compares the values the names give, as it does to tell which files share a group. Where any other column is in `group_by`, nothing says which groups an empty file had: its old rows stay, and `plan` and `run` warn with the files' names and `--full-refresh` (`loaded_files_empty`).
- **An accepted file is read when its group is read again,** and under a reread or a full refresh. A broken one fails the pipeline run with the target untouched.
- **A file merge may declare `watermark`,** a column of the data or a file column. It is only the age of a row: it limits nothing, and no value is recorded in load state. Under `duplicate_keys: newest` the greatest value wins within one extract, a tie fails, and a row is left out when the target's row of that key has a greater value; an equal value replaces it. A date more than a day ahead of scoot's clock fails the check, as for any merge that keeps the newest row, except where the watermark is a name part, of the file or of the sheet: a file named for a day still to come, a forecast or a period's end, loads. The comparison with the target's row is #406's: a merge from a database makes none outside a sweep.
- **Without `duplicate_keys: newest` the later read wins.** The closing line warns when a changed file was read again (`changed_file_read_again`).
- **One key in two files of one set** fails under `duplicate_keys: fail`, as today, and the error names the files the two rows came from.
- **A column the target lacks is added,** and the rows of loaded files stay NULL there. The run reads only its ordinary file set and warns with `--reread` named (`loaded_files_lack_column`).
- **`--reread`** reads every matching file under `merge` and `group_replace`, and stays refused on `append`. **`--full-refresh`** reads the files that match now and rewrites the list; `plan` and `run` warn first with the loaded files that no longer match and the rows that will not come back. Acceptances do not survive either.
- **`--sweep` has no effect on a file pipeline.** The run says so and names `--reread`.
- **Fingerprints** of a group or a target are left to their own spec.

### 16. A pipeline run

The four stages stand. What is new sits in the extract stage:

1. **List** under the pattern's fixed part, match, and check every matching file's name parts.
2. **Decide the file set** from the list of loaded files, the strategy and the settling time. For a loaded file whose listing moved, fetch and hash it to tell a changed file.
3. **Check the disk, then fetch** the whole file set (remote kinds), hashing as the bytes arrive; or hash in place (`local`).
4. **Read and convert** every data file of the set, in name order, into the extract table. CSV: scoot's tokenizer, each file read once, its header found and every field converted on the way, through the table function of ADR 0015. Parquet: the footers compared, then DuckDB's reader. Excel: the format reader, the declared read, the conversion, through the table function of ADR 0015.
5. **Report every value that does not fit,** across the whole file set, and fail if there is one.
6. **Delete the fetched copies.**

- **Every failure found only by reading is `extract_failed`:** a damaged or encrypted workbook, a malformed CSV row, values that do not fit, an unexpected row, a file that changed while it was read, a lost connection, too little disk. The message says which. The failures a listing can show have codes of their own (section 24).
- **The target definition comes from the declaration,** for CSV and Excel, and from this run's files for Parquet columns with no declared type. A file set that lacks a column the target has is a removed column and fails as for any pipeline; a new column is added.
- **A run with an empty file set succeeds, changes nothing and creates no target.** The closing line says so.
- **The apply stage writes the list of loaded files in the commit that changes the target:** a row for each data file read, with its listing, its hash and its rows.

### 17. `plan`

- **Its promise for a file pipeline:** a plan reads no row into a table, and nothing is written. A Parquet footer and a CSV header are metadata. The line "no source rows were read" gives way to one that says what was fetched and why: `3 data files (41 MB) were fetched: 2 to compare their columns, 1 to see whether it changed`. A `local` file hashed in place is counted there as read.
- **It fetches only** the loaded files whose listing has moved, and the file set of a Parquet pipeline whose columns are not all listed with a type. It never opens a CSV file's rows or a workbook, with one exception: under a group replace that groups by more than the file's name gives, it looks for a first row in each changed file that gave rows before, whose bytes it has already read to hash them (section 15). So it cannot show a missing header, a missing sheet, or an encrypted or damaged workbook, and says so in one line that names `scoot preview`.
- **Counts, always:** names listed, matched, passed over as hidden, still settling, left out as loaded, and in the file set; the file set split into new, changed, read again with its group, accepted, and read under a reread.
- **Names.** The text shows the first ten of the file set and "and N more"; past ten it gives each name part's distinct values with counts. The JSON holds every file of the file set with its reason and its name part values. Matching files left out are counts in both.
- **A pipeline with nothing to review keeps one row,** with a note such as `2 of 36 matching files: 1 new, 1 changed`.
- **It blocks as a run would,** from the listing alone: no matching file without `no_files: ok`; a name that fits in more than one way; a name part whose text does not fit its type; a name the list cannot hold (`invalid_file_name`); a changed file under `append`; a missing list under `append`; Parquet files of one file set that differ; a Parquet type with no SQL Server type; and `settled_for` against an `ftp` server without `MLSD`.
- **It warns** on: loaded files gone from a group that is read again or from a full refresh, with files and rows; loaded files that hold no row now, where a group replace cannot take their old rows out; accepted files that would be read; a group or a target held while a loaded file settles (`held_while_settling`); a dropped target that would be loaded again (`loaded_files_without_target`); names that fit only when case is ignored (`file_name_case`); a backslash in the pattern (`file_pattern_backslash`), beside a block for no matching file too; a new column, naming `--reread`; a moved kind, host or root; a changed way of reading; a missing list under `merge`; `unknown_string_length` for Parquet text and bytes; and `settled_for` on an `s3` source.
- **`--sweep`** is listed with the pipelines it has no effect on, as today, and names `--reread`.
- **It does not look for loaded content under a new name,** and says so.
- **Not established:** what a plan costs after a moved root, when it hashes every matching file.

### 18. `validate`

It keeps one level: every finding is a problem with a file and a line, and it connects to nothing and checks that no path exists. It refuses:

- **In a source file:** a literal for a secret; an `sftp` source with none, or more than one, of `host_key`, `known_hosts` and `trust_host_key`; both `password` and `private_key`; a certificate key under `encrypt: disable` or an `http://` endpoint; an `s3` source without `region`; a `local` root that is not absolute.
- **In a pipeline file:** `files:` beside `table`, `query` or `query_file`; `files:` without `format:`, or on a source that is not a file source; `chunks`, `window`, and a `watermark` under `append`; the pattern faults of section 5; a `csv:` or `excel:` block on another format; a CSV or Excel column with no type; a type off the fixed list; `binary` or `varbinary` for CSV or Excel; a key on a column whose type cannot take it; a `formats` entry with a letter that is not known, a time zone offset, or two runs of digits of unfixed width with nothing between them; a date format without a day, a month and a year; a `thousands_mark` equal to the `decimal_mark`; `symbols: ["%"]`, naming `percent: true`; `yes` without `no`, or lists that share a word; an empty `null_words` entry; an `encoding` outside the four; a file column named as a column of the data, used where section 6 forbids, or of a type it cannot be; `from: sheet_name` outside Excel; an `excel:` block without `every_row_has`; a literal `excel.password`.
- **A format or kind not yet built** (section 2).

### 19. `doctor`

- **`source_connects` keeps its name.** For a file source it connects, logs in and lists the root once, and fetches nothing; for `local` it checks that the root exists, is a folder and can be listed. So `doctor` says nothing of any data file.
- **A failure says which step failed:** reaching the host, the host key or certificate, the login, or the root.
- **On success the message names the setting in force when the connection is not fully checked:** `trust_host_key: true`, `encrypt: disable`, `trust_server_certificate: true`, or an `http://` endpoint. Information, not a warning. For `ftp` it says whether the server offers `MLSD`.
- **One new warning,** `settled_for_without_mlsd`, on an `ftp` source without `MLSD`: it names the pipelines that declare `settled_for` there. It is the first `doctor` finding about a pipeline's settings.
- **`env_var_set`** covers every variable a file source and an `excel.password` name.

### 20. What a run logs, and `status`

- **One INFO line for each data file read,** under the event `file_finished`: the file, its rows read, its bytes, its duration, and the rows dropped, in total and by each rule.
- **One line for the fetch,** under the event `files_fetched`: `fetched 12 files, 340 MB in 41 s`. Its time is counted inside the extract stage.
- **Every warning of a file pipeline that is about its data files carries a `code`** in the JSON log. Warnings that a pipeline of any source can give have none: a fetch tried again, whose event is `attempt_retried`; a commit that landed though its answer was an error; the keys of an extract that replace rows unlike them; a load table that was not dropped (two); and a definition history that could not be read.
- **The closing line** counts new files, changed files and files read again with their group apart; under `duplicate_keys: newest` the rows left out because the target's row is newer; and says so when the file set was empty or files were left as still settling.
- **Only logged, never recorded:** the count for each rule and each file. A rule's name can hold the author's `drop_rows` text, and scoot's records are to hold no value of a row (the owner's decision, 28 December 2026). So the record's `error_message` keeps, of the values that did not fit, each column's count and the places of its first values; the values themselves are in the run's result and its log. The same holds for a pipeline of any source. Of a merge that fails over its keys, such as one key on more than one row, it keeps how many keys, which columns are the key, and for up to five keys the number of rows and the data files they are in. Of rows that fail the check before writing it keeps each column, its type and the number of rows. A message of SQL Server's own is recorded as it was sent, and some of them quote a value or part of one: 245, 2628, 2627 and 2601 (ADR 0018). **Of a file that is not as declared** (the owner's decision, 29 December 2026): where a column is not found, the record keeps the missing columns and how many columns the row taken for a header names, or in a workbook the number of the nearest row, and none of the names, which are values where a file came without its header. Where two columns fit one entry, a column stands at another place than its entry says or a header is a file column's name, it keeps the places and not the headers. Of a Parquet file whose rows DuckDB cannot read it leaves out DuckDB's words, which can quote a value. It names the cell of a damaged workbook and leaves out its text. The chunk value an SSAS extract failed on is recorded: it says which statement failed.
- **Plain `status` is unchanged.** It compares no figure of a run with the usual, so an unusual count of dropped rows is seen in `status --run` alone.
- **`status --run`** shows `source: drop (sftp), files 2026/sales-{month}.csv` and a line such as `files: 36 matched, 2 read (1 new, 1 changed), 34 left out; 14 rows dropped`. Files still settling, or waiting for one that is, follow the files left out in brackets, `33 left out (2 still settling)`, and the loaded files a reread read are counted apart from new and changed ones.
- **`status --history`** shows how many loaded files the target has, how many of them are accepted, and the newest one loaded. It shows no watermark value: none is recorded.

### 21. `scoot files`

The first subcommands, and the first commands besides `run` to write scoot's records. The pipeline is positional. Each is for one pipeline in one environment.

| Command | Does |
|---|---|
| `scoot files list <pipeline> -e ENV` | Lists the loaded files, with `--file` (exact names or a file pattern) and `--format json`. Reads scoot's records only |
| `scoot files forget <pipeline> --file …` | Removes the rows. A forgotten file is new to the next run. Reads the records only |
| `scoot files accept <pipeline> --file …` | Records a file as loaded without loading it, with who did it and when. It connects to the source, fetches and hashes each file so a later change is still noticed, and refuses a name that does not match now, or one the list cannot hold (`invalid_file_name`, for a run), before anything is read |

- `forget` and `accept` write under the target's lock, print each file they touched, take `--dry-run` and never prompt. `--file` is compulsory on both.
- `scoot files` keeps its own pattern argument; the pipeline's `except:` and hidden-name rule hold for `run`, `plan` and `preview`.

### 22. `scoot preview` and `scoot suggest`

**`scoot preview <pipeline>`** needs only the source, and reads no environment. A problem in the project file, the pipeline's own file or its source's stops it; one in another pipeline's file or another source's is passed over. It works for every format, and is where an encrypted, damaged or over-limit workbook is first reported outside a run.

- It reads the newest matching file, or `--file`.
- **It shows the values of the first 20** records of a CSV file, or rows of data of a workbook, counted over the workbook. `--records N` shows the first N and `--all-records` every one. The whole file is read and converted whatever is shown, and every value that does not fit is reported.
- **For a workbook** it goes through the sheet row by row, saying what became of each: header, read, dropped and by which rule, heading, blank, the end and why, below the end. `--table` shows the table and the dropped rows by reason. It lists the columns with where each was found, marks file columns as from the file, names the headed columns that are not loaded, and says where hidden rows or columns were loaded. With no columns declared it shows the raw cells and points to `suggest`.
- **It shows each value beside what it became** under the declared type, and every value that does not fit, worded as the run words it. It marks a date-formatted cell that landed as a number in a number column, a `date` column that dropped a time, a value that was rounded, and a cell whose format shows by the viewer's settings.
- **For CSV:** the header against the listed columns, the file's columns that are not loaded, and each record beside what it became.
- **For Parquet:** the file's columns and types alone, against the declaration, and no row; with `--all-files`, the footers of the whole file set compared.

**`scoot suggest <pipeline or file>`** (E6), with `--sheet`, `--range` and `--header`, prints a draft declaration for a workbook and then its preview, and writes no file. The preview shows the first 10 rows of data and the last 5 of each sheet, so that a total at the foot of a long table is in sight; `--records N` and `--all-records` are preview's. An encrypted workbook given by its path is opened with `--password-env NAME`, the environment variable that holds its password, and the draft declares it; beside a pipeline, which declares its own, the flag is refused. A draft from a pipeline keeps its `files` and its `except:`, so a workbook the pipeline leaves out is not drafted from. Source, target and strategy are left blank, so `validate` refuses the draft as it stands. A guess is made there, once, for a person to check; a run never guesses. This spec fixes its arguments and that rule, not how it guesses. (**Run** on the prototype: of seven sheets made after it was tuned, two drafts were wrong without saying so.)

### 23. State schema

One migration, which raises the state schema version by one. It adds a table and columns, and lets `load_state.run_id` be NULL, for a record that an operator wrote by accepting files. It rewrites nothing.

**`loaded_files`**: load state. One row for each data file a target's rows came from.

| Column | Holds |
|---|---|
| `project`, `target`, `file_name` | Primary key. `file_name` is the name under the root, `nvarchar(450)`, compared exactly, case included: the column has a binary collation |
| `size_bytes`, `modified_at`, `etag` | The listing when the file was read. `etag` on S3 only |
| `sha256` | Of the file's bytes |
| `rows_loaded` | The rows the file gave the extract |
| `loaded_at`, `run_id`, `pipeline` | When, and by which pipeline run. `run_id` is NULL for an accepted file, which no run loaded |
| `accepted`, `accepted_by` | Whether an operator recorded it without scoot loading it, and who |

- **A `load_state` row of kind `loaded_files`,** format 1, stands beside the table. Its document holds the source's kind and address down to the root, and the hash of how the files are read (section 14). Its presence is what tells a missing list from an empty one.
- **The names are data,** and a later engine must read them as this one wrote them.
- **It must be readable by file name from SQL,** so that an author who declares a `file_name` column can trace a row to the run that loaded its file.

**`pipeline_runs`** gains, all NULL for any other source:

| Column | Holds |
|---|---|
| `file_pattern` | The pattern as declared |
| `files_listed`, `files_matched`, `files_read`, `files_left_out` | Counts |
| `files_changed`, `files_group_read_again` | Of the files read, the changed files, and the loaded files read again with their group, accepted ones among them (added by the follow-up to #410) |
| `files_reread` | Of the files read, the loaded files read for a reread, which are neither changed nor read again with their group |
| `files_settling` | Of the files left out, those still settling and those that wait for one that is. The others were loaded files |
| `rows_dropped` | One total, of rows dropped by declared rules |

- `rows_extracted` stays the extract's rows. **`source_object` is empty** for a file pipeline, which has none. `source_kind` takes `local`, `sftp`, `ftp` or `s3`; the four are fixed once released.
- A recorded watermark is never written for a file pipeline.
- **Why a merge read what it read,** which the run record holds for every merge, is `new_files` for one that read the files new or changed since its list was written, or none. One that read every matching file records `first_run`, `full_refresh` or `reread`, or `loaded_files_missing` where none of those applies and there was no list, whether the target has rows or not (added by #463). A list that is there and empty records `new_files`.

### 24. The engine interface: codes and fields

These names are a contract once released (ADR 0007 of the engine result types). The owner accepted them as written.

**Pipeline error codes** (a plan's block and a run's failure)

| Code | When |
|---|---|
| `no_matching_file` | No matching file without `no_files: ok` |
| `ambiguous_file_name` | A name fits the pattern in more than one way |
| `invalid_name_part` | A name part's text does not fit its type |
| `invalid_file_name` | A matching file's name is one the list of loaded files cannot hold: over 450 characters, ending in a space, or not valid UTF-8 |
| `changed_file` | A changed file under `append` |
| `loaded_files_missing` | The list is missing under `append` |
| `loaded_file_renamed` | After the root moved, loaded content under a new name, under `append` |
| `files_differ` | Parquet files of one file set differ |
| `settling_time_unknown` | `settled_for` against an `ftp` server without `MLSD` |

Reused: `refused_type`, `load_state_damaged`, `source_unreachable`, `source_metadata_failed` for a folder that cannot be listed or that the pattern names and is not there, and `extract_failed` for every failure found only by reading.

**Engine error codes** of the three new commands (exit 2, the operation could not do its job)

| Code | When |
|---|---|
| `preview_refused` | Added by #412. `scoot preview` has nothing to show: the pipeline reads no data file, no file matches, the source cannot be reached or listed, or `--all-files` is given for a format whose files are not compared |
| `suggest_refused` | Added by #420. `scoot suggest` has nothing to draft from: the pipeline reads no workbooks, no file matches, the source cannot be reached or listed, the path is of no `.xlsx` or `.xlsm` file, the workbook cannot be opened, or no row looks like a header |
| `files_refused` | Added by #409. `scoot files` is asked for what it cannot do, with nothing written: the pipeline reads no data files, no file is named, a name or a pattern picks none, a file cannot be read to hash it, the list cannot hold a file's name, or the target's load state is damaged |
| `target_lock_held` | Added by #409. `scoot files forget` or `accept` while a run holds the target's lock |
| `source_unreachable` | Added by #409. `scoot files accept` cannot reach the source or list its files |

**Warning codes** (in a plan, and as `code` on a run's warning lines)

| Code | When |
|---|---|
| `loaded_files_gone` | Loaded files no longer match, in a group read again or a full refresh; with files and rows |
| `loaded_files_empty` | Loaded files that gave rows hold none now, under a group replace that groups by more than the file's name gives; their old rows may remain. The warning names `--full-refresh`, and says that it fails on an empty extract where no matching file holds a row |
| `loaded_files_without_target` | The target was dropped and its list was not; every matching file is read, with the files and rows that will not come back |
| `held_while_settling` | A loaded file still settling holds its group, or the whole target where a run replaces every row |
| `file_name_case` | Listed names fit the pattern only when case is ignored, and are not read |
| `file_pattern_backslash` | The pattern holds a backslash, and files would fit it with each read as `/` |
| `accepted_files_read` | Accepted files would be read |
| `loaded_files_lack_column` | A new column; the rows of loaded files stay NULL |
| `root_moved` | The source's kind, host or root changed |
| `reading_changed` | How files are read changed |
| `loaded_files_missing` | The list is missing under `merge` |
| `settled_for_no_effect` | `settled_for` on an `s3` source |
| `same_content_loaded` | A new name with content already loaded, or two new files of one run with the same content, under `append` |
| `changed_file_read_again` | A changed file was read again by a merge without `duplicate_keys: newest` |

Reused: `unknown_string_length`. **Read reasons:** `new_files` and `loaded_files_missing` (section 23). **Doctor warning:** `settled_for_without_mlsd`.

**Events**

| Event | Fields beside the common ones |
|---|---|
| `file_finished` | `file`, `rows`, `rows_dropped`, `dropped` (an object: a count for each rule), `bytes`, `duration_ms` |
| `files_fetched` | `files`, `bytes`, `duration_ms` |

**The plan document** gains a `files` object on each pipeline, `null` for any other source, as the watermark and sweep parts are:

| Field | Holds |
|---|---|
| `listed`, `matched`, `hidden`, `settling`, `loaded` | Counts |
| `fetched` | `files` and `bytes`, and why: `compared`, the files whose footers were read to compare their columns, and `hashed`, the loaded files read to see whether they changed. A file read for both is in both and once in `files` |
| `file_set` | An entry for each file: `name`, `reason` (`new`, `changed`, `group_read_again`, `accepted`, `reread`) and `name_parts` |

`source_type` in a plan entry and `source_kind` in `status` take the four new kinds. `preview`, `suggest` and `scoot files` are new methods of the engine interface with result types of their own; their text is not a contract, and the fields of `scoot files list --format json` are the columns of `loaded_files`.

### 25. Where today's code assumes a database

Read from `main` at `11b5e1a` (`docs/research/what-assumes-a-database-source.md` on branch `research/what-assumes-a-database-source`, which cites the place of each). The source interface of ADR 0012 and the rows-in-Go seam of ADR 0015 fit a file source as they stand. The tracer changes these seams:

- **The pipeline file,** which can only say table, query or query file.
- **The interface's query value,** which is a source object or a statement. It gains the third form; the format and its settings go beside the extras a kind ignores.
- **The run record's `source_object`,** and what a watermark records it read. A file pipeline must never be recorded as "a query".
- **`plan`'s promise** to read no source row.
- **Redaction,** which knows password keys only.
- **"No such source object",** which a file source never gives.
- **The check before writing,** whose message cannot name a cell. The conversion names it, in the extract stage.

**Every switch over source kind that falls through to SQL Server gets a case for each file kind, or fails on a kind it does not name.** Found so far: the plan's source type, the derivation of the target definition, the watermark's type family, the overlap, the cut of a reread's start, the variables a source needs, the problems of resolving them, the redactor's list, `validate`, the connection, and the generated schema. A pipeline with no `table` counts as a query today and would be blocked as `code_page_string_in_query`; a file pipeline must not land in that case. A test walks the kinds so that a missed case fails.

**Modules.** New packages keep the import rules of the step 1 spec: the workbook reader, the conversion, the number as shown and the pattern matcher are pure, and import neither DuckDB nor a driver. Each file source driver is the only importer of its library.

### 26. Speed floors

- **Excel:** a floor for a sheet of design size, measured from opening the workbook to its last row in the extract table. **Set in the build,** at E4, when the reader, the conversion and the hand-off to DuckDB first run together.
- **CSV:** a floor as a ratio of scoot's read (every field as text, then the conversion) to DuckDB's own typed read of the same file, on a generated file of 3,000,000 rows by 20 columns. **Set in the build,** in the tracer, when the conversion first runs on that file. (**Run** on the research's probe, a busy machine, with the conversion done in DuckDB: about 4 to 7 s against 3 to 6 s.)
- **Parquet:** none. Nothing of scoot's stands between the file and the extract table.
- Both are measured as the Oracle and SQL Server floors are: by a workflow started by hand, on a GitHub runner, never by a pull request, and recorded in the maintainers' benchmarks document.

## Testing Decisions

A good test here checks what a user or a caller can observe: the rows in a target, the rows in `_scoot`, a result document, an exit code, a log line's fields, the text of an error that names a cell. It does not check which statements were sent or how a module is arranged inside.

**The three seams of the step 1 spec stand, and no top-level seam is added.** The owner agreed the seams below.

| Seam | What it runs | Covers |
|---|---|---|
| **The engine interface** (the main seam) | `go test` drives the engine in-process with real DuckDB and a real SQL Server target, over `local` file sources and generated files | Every behaviour, once: each format, each strategy over a file set, loaded and changed files, the list in `_scoot`, `plan`, `preview`, `scoot files`, the log's events, every code of section 24. One end-to-end pipeline run for each remote kind |
| **The image's CLI** | The built image's commands as a subprocess | `preview`, `suggest`, `files`, and that `plan`, `validate`, `doctor` and `status` word a file source as sections 17 to 20 say |
| **The pure modules** | Go only, no DuckDB | The pattern matcher; the conversion; the number as shown; `validate` for every refusal of section 18; plan text and JSON as golden files |

Two narrower seams, each fixed by an ADR, sit under the engine interface:

- **The Excel format reader's one interface** (ADR 0027). In the pull-request suite: the generated messy workbooks, the generated fault workbooks (64 in the prototype, one for every fault found in a real file), the cut-at-every-byte test and the random-change test, each read by the tokenizer and through `encoding/xml`, which must agree. Outside it, because it needs the network and a few minutes: the public workbooks, fetched against checksums and never committed, compared cell by cell with a parser that shares no code with any Go reader. excelize may be read beside them from a Go module of its own. Decryption is proved on the real encrypted workbooks as fixtures with stored hashes, since the other implementation is itself wrong for 192-bit keys.
- **The driver interface of the file source kinds.** One shared suite of list-and-fetch cases runs against each kind: `local` on a temp folder, and each remote kind against its container. ADR 0020's faults (a stall, a cut connection, a file that changes or grows, a size that does not match) run against in-process fakes at this seam, since a container cannot stop at an exact byte. Behaviour above the driver is not repeated for each kind.

**Containers,** added to the one compose file, each pinned by digest, about 51 MB more to pull:

| Kind | Image | Notes |
|---|---|---|
| `sftp` | `atmoz/sftp:alpine` | Needs OpenSSH's per-source penalties switched off by a drop-in, or the tests meant to fail lock out those meant to pass |
| `ftp` | `delfer/alpine-ftp-server` (vsftpd), as explicit, implicit and plain services | It demands TLS session reuse and has no `MLSD`. Passive ports are published unchanged, with a different range for each `DATABASE_SET`. Seed it by a mount or under TLS 1.2: an 8 MiB upload under TLS 1.3 failed with 426, for a reason **not established** |
| `s3` | `versity/versitygw`, over HTTP and HTTPS with the test CA | It checks signatures and the region and stores checksums. A test of `path_style: false` must use a host name, not an IP |

`stilliard/pure-ftpd` covers the `MLSD` path, and a second S3-compatible store may run in an opt-in profile, as the code-page Oracle does. The image with no licence file is run, not copied. The three kinds run in GitHub Actions; there `MLSD` runs against a fake in the test's own process alone.

**Tables of cases.** The conversion is tested as a table: a value, its kind, a type, the keys, and the result or the reason, covering every rule and consequence of ADR 0026, the cases its amendment settled, and that a CSV field and an Excel cell of the same text give the same result. The number as shown has a table of its own from ADR 0029. The pattern matcher has one for ADR 0023, two readings included.

**Fixtures are generated, never gathered.** The messy workbooks are made by a program (branch `prototype/messy-workbooks`: 19 workbooks and files, each with the table expected of it or why it should fail, and a 400,000-row ledger made on demand), so they can be committed. The build adds the four messes known to be missing where this spec covers them: European decimals and US and UK dates mixed in one column. CSV and Parquet fixtures are small and written out by the tests. No real server, bucket, file, table or column name is in the repo.

**Held to DuckDB's behaviour.** A test reads generated CSV files with scoot and with DuckDB's `read_csv`, under every key: whatever scoot reads DuckDB must read to the same values, but for the one difference ADR 0025's amendment names. The Parquet probes of the research are run again at a DuckDB upgrade.

**Contract tests** pin the new codes, event names and fields, the plan document's `files` object, the `scoot files list` document, and the JSON Schemas. Redaction is tested against real library error text for every new secret, a private key line by line. The saved-schema and upgrade tests of the records foundation cover the migration.

**Prior art.** The engine-interface tests of every strategy, of merge and of reread are the model for file pipelines. The SSAS source is the model for a kind with no source object. The Oracle TCPS and SQL Server 2017 services are the model for a container with a test CA. The two floors and their workflows are the model for section 26. The prototypes hold the rest: `prototype/workbook-reader` (the reader, the conversion, the number as shown, decryption and their tests), `prototype/messy-sheet-declaration` (the declared read and `preview`), and the spike under `research/location-test-servers` (each server's settings and a script that starts them).

## Out of Scope

- **Writing, moving, archiving or deleting files.**
- **Legacy `.xls` and `.xlsb`,** zip archives and JSON.
- **CSV encodings beyond UTF-8, UTF-16, Latin-1 and Windows-1252,** which need an extension.
- **Unpivoting a wide sheet.** It lands wide and is reshaped in dbt.
- **Sheets that are not tables:** forms, pivot tables, charts, comments, and colour that carries meaning.
- **Recalculating formulas.**
- **One record over two rows, and a table that carries on to a second sheet.**
- **The local UI** for declaring an Excel read.
- **DuckDB's `excel` and `httpfs` extensions.**
- **Ambient credentials:** an AWS profile, single sign-on or role, an SSH agent, a private key file, `server_certificate` pinning. A key file path is the first thing to add if developers ask.
- **Sharing fetched copies between pipelines of one run,** and reading part of a remote Parquet file.
- **A bound on the list of loaded files,** and any expiry of it.
- **A run, load-time or hash column on target rows.**
- **Setting bad CSV rows aside.**
- **A `watermark` on a file `append`,** and fingerprints for file pipelines, each left to its own spec.
- **A key to raise the workbook limits,** and tokenizing a sheet on several goroutines.
- **Active mode FTP, and a time zone key for FTP listings.**

## Further Notes

**Settled by the owner for this document, 27 December 2026**

1. The build order of section 2: the tracer, loaded files, Parquet, Excel, then the remote kinds.
2. Inside Excel: the number as shown third and decryption fifth, each piece a checkpoint.
3. A speed floor for CSV, set in the build; none for Parquet.
4. The test seams as written above.
5. The code names and the field names of sections 23 and 24.
6. ADR 0028 is amended in the pull request that adds this document: `region` is always required; scoot switches S3 response checksum validation on; FTPS always has a session cache and a server name; SFTP host key algorithms come from the keys given.
7. `format:` is a compulsory key, never taken from the file's ending.

**Decided while assembling, for the owner to overturn in review.** No ticket says these; each follows from a rule that is settled.

- An Excel column's entry must give a type, as a CSV column's must. The prototype let one default to text; ADR 0026 has no plain words and nothing is guessed.
- A format or a source kind that is not yet built is refused by `validate` by name, so pieces can merge to `main` in the order of section 2.
- A `load_state` row of kind `loaded_files` holds what section 14 compares, and its presence tells a missing list from an empty one.
- `file_name` in `loaded_files` has a binary collation, since ADR 0021 compares names exactly, case included.
- With neither `sheet` nor `sheets`, a workbook must hold exactly one readable sheet. The prototype's simplest example names no sheet.
- Where two tickets disagreed, the later one is written here: the run record's `source_object` is empty and the pattern has a column of its own (the commands ticket, over the words ticket).

**Carried as not established**

- Nothing was opened in Excel or LibreOffice: what Excel shows for a format is read from the standard.
- A workbook from Google Sheets; drift between Excel's editions; a real encrypted workbook of design size.
- On Windows, through `scoot.exe`: a Parquet file, a strategy other than `append`, an encrypted workbook, any remote source, and a share as a `local` root. The Windows job loads CSV files and a workbook from a `local` root on the machine's own disk into SQL Server 2022 under `append`, and runs the tests that need no database: the readers of the three formats, decryption, and the folder lock.
- Real AWS S3, an IIS or appliance FTP server, and a private key's text carried through Airflow.
- What the check for two readings of a name, a first run over a large folder, and a plan after a moved root cost.
- Whether `short_date:` is wanted often: the cells under format 14 may mostly sit in `date` columns, where the format does not count.

**The map's destination line** still says Excel is "built on excelize". ADR 0027 overturned that, and this document follows the ADR.

**Docs.** The authoring guide gains a part for file sources and one for workbooks, written from the declaration prototype's gallery; the operations guide gains `scoot files` and what to do with a changed or broken file. Each ticket that adds an author-facing key adds its lines.
