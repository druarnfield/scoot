# Authoring pipelines

For the person who writes a project's files. Words in **bold** are defined in the [glossary](../GLOSSARY.md). Run `scoot validate` as you go: it needs no connection, reports every problem in a file at once with its line, and lists the variables the project refers to.

## Moved to pages of their own

Everything of this guide but [Files](#files) is now on these pages.

- [Merge](reference/merge.md)
- [An Oracle source](reference/oracle-source.md)
- [The types of an Oracle source](reference/oracle-types.md)
- [The pipeline file](reference/pipeline-file.md)
- [Previewing and checking](reference/previewing-and-checking.md)
- [The project file](reference/project-file.md)
- [The files of a project](reference/project-layout.md)
- [Selectors and tags](reference/selectors.md)
- [Encrypting a SQL Server connection](reference/sqlserver-encryption.md)
- [A SQL Server source](reference/sqlserver-source.md)
- [The types of a SQL Server source](reference/sqlserver-types.md)
- [An SSAS source](reference/ssas-source.md)
- [The statement of an SSAS pipeline](reference/ssas-statements.md)
- [The types of an SSAS source](reference/ssas-types.md)
- [Strategies](reference/strategies.md)
- [A sweep](reference/sweep.md)
- [What the target looks like](reference/target.md)
- [A watermark and its overlap](reference/watermark.md)
- [What is tested](reference/what-is-tested.md)
- [Choosing a strategy](explanation/choosing-a-strategy.md)
- [What a watermark loses in silence](explanation/what-a-watermark-loses-in-silence.md)
- [Repair a collation changed by hand](how-to/repair-a-collation-changed-by-hand.md)

## Files

A file source is a place where data files live, and a pipeline that reads one loads a file's rows as it would a table's. This much is built: a `local` source, an [`sftp` source](#an-sftp-source), an [`ftp` source](#an-ftp-source) and an [`s3` source](#an-s3-source), the CSV or [Parquet](#parquet-files) files or the workbooks a pattern picks, under any of the four [strategies](reference/strategies.md).

```yaml
# sources/sales_share.yaml
type: local
root: /mnt/sales_share
```

**`root` is the folder the files are under,** and its one key. It is an absolute path on the machine scoot runs on, or of a share mounted there, and may be a reference to a variable. A source of type `local` takes no other key and has no secret. In the image the folder has to be mounted into the container.

```yaml
# pipelines/sales/orders.yaml
source: sales_share
files: 2026/orders.csv
format: csv
target: staging.orders
strategy: full
columns:
  order_no: nvarchar(20)
  units: int
  net: {type: "decimal(18,2)", nullable: false}
  ordered_on: date
```

- **`files` is the file's name under the root,** or a pattern that picks several ([below](#picking-files-by-a-pattern)), with `/` between folders on every machine, and its case counts. A listed name that fits only when case is ignored is not read, and `plan` and the run warn of it (`file_name_case`). A backslash is a character of a name and no folder's end, on Windows too: `in\orders-*.csv` matches nothing under a folder `in`, and where files would fit the pattern with each backslash read as `/`, `plan` and the run warn (`file_pattern_backslash`), counting them and giving the pattern as it should be written. It never starts with `/` and never holds `..`. Each run reads every matching file whole, and under `full` what they hold is what the target holds afterwards.
- **`format` is compulsory** and is never taken from the file's ending.
- **`columns` is every column the pipeline loads,** in the order the target has them. Each entry gives a type from [the list a column override takes](reference/target.md#column-overrides), as the type alone or as `{type: ..., nullable: false}`. A column is nullable unless it says otherwise. `binary` and `varbinary` are refused. An entry may also say how the column's values are written ([below](#how-a-columns-values-are-written)). [File columns](#file-columns), which come from a file's name or a row's place, stand after them.
- **A column is found by its header's name,** so a file whose columns move still loads. A name matches its header whatever the case, with a space, a line break, `-` and `/` in either read as `_`: `order_no` finds `Order No` and `ORDER-NO`. A column of the file that is not listed is not loaded. A listed column the file lacks fails the pipeline run, naming the data file, and so does a listed name that two of the file's columns have. [Finding a column](#finding-a-column-in-a-csv-file) has the keys for a file these rules do not suit.

### An sftp source

```yaml
# sources/supplier_drop.yaml
type: sftp
host: sftp.supplier.example
user: {env: SUPPLIER_DROP_USER}
root: /outgoing/orders
private_key: {env: SUPPLIER_DROP_KEY}
host_key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMadeUpForTheGuideAndNoServersKeyAtAll00000
```

| Key | Values | Rule |
|---|---|---|
| `host` | a name or an address | Compulsory |
| `port` | a number | Default 22 |
| `user` | a login | Compulsory |
| `root` | a folder on the server | Compulsory. The folder the files are under, as the server names it: `/outgoing/orders`, or a path from the login's own folder with no `/` first |
| `password` | `{env: NAME}` | The login's password. A secret |
| `private_key` | `{env: NAME}` | The text of a private key, in the OpenSSH or a PEM form, with its line breaks. Never a path. A secret |
| `private_key_passphrase` | `{env: NAME}` | The passphrase of an encrypted `private_key`. A secret |
| `host_key` | one line, or a list of them | The server's public key as `known_hosts` and `ssh-keyscan` write it without the host: its type, then the key. A list is for a server with several keys, or one whose key is about to change |
| `known_hosts` | a path | A `known_hosts` file on scoot's machine that names the host |
| `trust_host_key` | `true` | The server's key is not checked: anyone who can stand between scoot and the server can read the login and the files |

- **One login.** `validate` refuses a source with both `password` and `private_key`, one with neither, and `private_key_passphrase` without `private_key`. Each of the three is a reference to a variable: a secret written in the file is refused.
- **One check of the host key.** `validate` refuses a source with none of `host_key`, `known_hosts` and `trust_host_key: true`, and one with more than one of them. `trust_host_key: false` says nothing, and is refused where it stands alone.
- **The variable holds the key itself,** every line of it. A key that reached the variable on one line, as some secret stores and `.env` files leave it, is refused at login with a message that says so, and so is an encrypted key with no `private_key_passphrase`.
- **Scoot asks the server for a key of the types you gave,** so a server with an RSA key and an Ed25519 key presents the one `host_key` or `known_hosts` holds. When the key it presents is not one of them, the message shows the key it presented and its type; compare it with what the server's owner gives you before you write it into the source.
- **Each data file is fetched whole before any is read,** to a copy on scoot's machine that is deleted when the extract ends: [File sources](operations.md#file-sources) says where and how much room it takes.
- **A link on the server** to a file is listed as that file. A link to a folder is not followed.

`scoot doctor` connects, logs in and lists the root without a run.

### An ftp source

```yaml
# sources/carrier_ftp.yaml
type: ftp
host: ftp.carrier.example
user: {env: CARRIER_FTP_USER}
password: {env: CARRIER_FTP_PASSWORD}
root: /outgoing/orders
```

| Key | Values | Rule |
|---|---|---|
| `host` | a name or an address | Compulsory |
| `port` | a number | Default 21, or 990 under `encrypt: implicit` |
| `user` | a login | Compulsory. A server that takes anyone is `user: anonymous`, with any password |
| `password` | `{env: NAME}` | Compulsory. A secret |
| `root` | a folder on the server | Compulsory. The folder the files are under, as the server names it: `/outgoing/orders`, or a path from the login's own folder with no `/` first |
| `encrypt` | `explicit`, `implicit`, `disable` | Default `explicit`: scoot asks for TLS with `AUTH TLS`, and the connection fails if the server has none. `implicit` is TLS from the first byte. `disable` is plain FTP: anyone on the way can read the password and the files |
| `trust_server_certificate` | `true`, `false` | Default `false`. `true` encrypts and does not check the certificate |
| `host_name_in_certificate` | a host name | Checks the certificate against this name instead of `host` |
| `certificate` | a path ending `.pem` or `.der` | A CA file to check the certificate against, in place of the machine's own CAs |
| `tls_min` | `1.0`, `1.1`, `1.2`, `1.3` | The oldest version of TLS to take. Default 1.2 |

- **The files are encrypted whenever the login is.** Under `explicit` and `implicit` alike each listing and each file comes over TLS, and each of those connections resumes the TLS session of the login, which some servers demand.
- **The last four keys need TLS.** `validate` refuses each of them under `encrypt: disable`. It also refuses `certificate` or `host_name_in_certificate` beside `trust_server_certificate: true`, which checks the certificate against nothing.
- **Passive mode only.** The server opens a port for each listing and each file, and scoot connects to it, on the address it reached the server at. A firewall must let scoot through to the server's passive ports as well as to `port`: where it does not, the login works, and listing the root fails with a message that names the port.
- **A server without `MLSD` gives no time an age can be counted from.** `MLSD` is the listing whose times are to the second and in UTC. Without it scoot reads the older `LIST`, whose times are to the minute, or to the day once a file is about six months old, in a time zone the server does not state. Scoot records the time as if it were UTC, so `modified_at` in the list of loaded files is then the server's own clock and may be hours off. Loading works all the same: a file whose listed time moves is fetched once and compared by its bytes. [`settled_for`](#a-file-still-being-written) does not: `plan` blocks the pipeline and a run fails with `settling_time_unknown`. `scoot doctor` says whether the server offers `MLSD`.
- **Only files are listed.** A link is passed over, to a file or to a folder, because a listing does not say what it leads to: write the pattern for the file itself. A line of a listing that scoot cannot read fails the pipeline run and is shown in the message, since a data file may be behind it.
- **A name that starts with `.` may not be listed at all.** Many servers leave such names out unless they are set up to give them.
- **Each data file is fetched whole before any is read,** as from an `sftp` source: [File sources](operations.md#file-sources) says where and how much room it takes.

`scoot doctor` connects, logs in and lists the root without a run.

### An s3 source

A bucket, or a folder in one, on S3 or on a store that speaks its protocol.

```yaml
# sources/archive.yaml
type: s3
bucket: example-archive
root: exports/daily
region: eu-west-2
access_key_id: {env: ARCHIVE_KEY_ID}
secret_access_key: {env: ARCHIVE_SECRET}
```

**This first form is not tested.** With `endpoint` left out it asks Amazon's S3 for the bucket in the host name. That form has never read a file, and nor has Amazon's S3 itself: every `s3` test that reads a file runs against Versity Gateway in a container, with `endpoint` set and `path_style: true`, as in the example below. Try yours with `scoot doctor` and `scoot preview` before you rely on it. [What is tested](operations.md#what-is-tested-of-file-sources).

```yaml
# sources/store.yaml: a store of your own, by its URL
type: s3
bucket: example-archive
region: us-east-1
endpoint: https://store.example:7070
path_style: true
access_key_id: {env: STORE_KEY_ID}
secret_access_key: {env: STORE_SECRET}
certificate: /etc/scoot/store-ca.pem
```

| Key | Values | Rule |
|---|---|---|
| `bucket` | a bucket's name | Compulsory. The name alone, with no folder |
| `root` | a folder in the bucket | Optional: without it the root is the bucket. Written from the bucket, with no `/` first: `exports/daily` |
| `region` | a region's name | Compulsory, always: scoot picks none. A store of your own has one too, often `us-east-1`, and may refuse another |
| `endpoint` | a URL | The address of a store that is not S3 itself: `https://` or `http://`, the host and, where it has one, the port, and nothing after them. The scheme says whether the connection is encrypted |
| `path_style` | `true`, `false` | Default `false`: the bucket is asked for at a host name of its own, `example-archive.store.example`, as S3 serves it. `true` asks for it in the URL's path, which most stores of your own need. Scoot never guesses it from `endpoint` |
| `access_key_id` | a key's id | Compulsory. Treated as a `user` is: a literal or a reference, and it may be printed |
| `secret_access_key` | `{env: NAME}` | Compulsory. A secret |
| `session_token` | `{env: NAME}` | For a temporary key. A secret |
| `trust_server_certificate` | `true`, `false` | Over HTTPS. `true` encrypts and checks no certificate |
| `host_name_in_certificate` | a name | Over HTTPS. The name the certificate must hold, where it is not the endpoint's host |
| `certificate` | a path ending `.pem` or `.der` | Over HTTPS. A CA file on scoot's machine, which replaces the system's CAs |
| `tls_min` | `1.0`, `1.1`, `1.2`, `1.3` | Over HTTPS. The lowest TLS version taken. Default 1.2 |

- **The keys in the source file are the only credential.** Scoot reads no AWS profile, no `AWS_…` variable, no single sign-on and no role of the machine it runs on, and no proxy from the environment. A source file with a wrong secret fails on a machine whose own profile would have worked.
- **Each of the two secrets is a reference to a variable.** `validate` refuses one written in the file. It also refuses a source without `region`, an `endpoint` that is not such a URL, a `bucket` with a `/` in it and a `root` that starts with one.
- **The four certificate keys mean what they mean for a SQL Server source** ([Encrypting a SQL Server connection](reference/sqlserver-encryption.md)). `validate` refuses each of them under an `http://` endpoint, which has no certificate, and `trust_server_certificate: true` beside `host_name_in_certificate` or `certificate`. Without `endpoint` the connection is to S3 over HTTPS, and they apply.
- **`path_style: false` against a store that wants `true` fails,** and the message says so: the store's name for the bucket does not resolve, its certificate does not hold that name, or it answers with something that is not the bucket's listing.
- **A folder is only a part of a name.** A bucket has no folders, so a `root` that holds nothing and a `root` that was mistyped look the same: `doctor` passes on both, and a run finds no matching file. An object whose name ends in `/` stands for a folder and is no data file.
- **Each data file is fetched whole before any is read,** as for an `sftp` source. The fetch asks the store for the object by the ETag its listing gave, so an object replaced between the listing and the fetch fails the pipeline run as a file that changed while it was fetched. The ETag is kept with the loaded file, and an object whose ETag differs from the one kept is fetched and hashed like one whose size or time differs.
- **Scoot checks the bytes that arrive against the checksum the store holds** for the object, where it holds one of the whole object. An object uploaded in parts has none of its whole, and is not checked this way.
- **[`settled_for`](#a-file-still-being-written) only delays the load.** A bucket lists an object once its upload is whole, so there is no half-written file to wait out. `plan` and the run warn (`settled_for_no_effect`).

`scoot doctor` lists the root with the keys, without a run, and names the step that failed.

### Picking files by a pattern

```yaml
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

- **A name part is a column of that name,** with no further line. It holds the text exactly as matched, as `nvarchar(450)`, and may be NULL by its definition. An entry under its name in `columns` gives it a type: see [File columns](#file-columns).
- **A name the list of loaded files cannot hold fails the pipeline run** before anything is read, and blocks `plan` (`invalid_file_name`): a matching file whose name under the root is over 450 characters, ends in a space, or is not valid UTF-8. Rename the file, or leave it out with `except`.
- **A name that fits in more than one way fails the pipeline run** and blocks `plan` (`ambiguous_file_name`), when the ways give a name part different texts. `sales-2026-10-north.csv` fits `sales-{month}-{region}.csv` as month `2026` and as month `2026-10`, and scoot picks neither. Write a tighter pattern, put the value in a folder's name, or leave the file out with `except`.
- **`except` is a list of patterns without name parts.** A file that fits one is not a matching file. So under `group_replace` a loaded file that `except` now leaves out leaves its group: its rows go from the target when the group is next read, and `plan` and the run warn first (`loaded_files_gone`).
- **A wildcard or a name part never matches a name or folder that starts with `.` or `~$`,** such as the lock file Excel leaves beside an open workbook. A pattern that writes those characters out picks one: `.archive/*.csv`.
- **No matching file fails the pipeline run** and blocks `plan` (`no_matching_file`): a mistyped pattern and a moved folder look the same as a quiet month. Where an empty folder is right, write `no_files: ok`, its one value. The pipeline run then succeeds, changes nothing and creates no target, whatever `allow_empty` says. A root or a folder that cannot be listed fails all the same, and so does a folder the pattern names before its first wildcard or name part that is not there (`source_metadata_failed`): `in/sales-*.csv` needs the folder `in`. An `s3` source cannot tell such a folder from an empty one, since a bucket has only names, and there it is `no_matching_file`, or a success under `no_files: ok`.
- **Files are read in the order of their names,** byte by byte, so a capital letter comes before a small one.
- **`validate` refuses** a pattern that starts with `/`, ends in `/` or holds a folder `..`, two name parts of one name whatever the case, two name parts with nothing between them, `**` beside other characters, and a name part in `except`.

### A file still being written

A supplier's upload can stall half way, and a file that is half there looks like a whole one. `settled_for` has a run leave a file until nothing has written to it for that long:

```yaml
files: in/orders-*.csv
format: csv
settled_for: 15m
```

- **A matching file is left for a later run until it has gone unmodified for the settling time,** under every strategy. Its age is counted from its modified time to the clock of the machine the run is on, taken once as the run starts. So a file dated ahead of that clock is left as well, until the clock has passed its date by the settling time.
- **It is written as whole numbers with their units,** `d`, `h`, `m` and `s`, the larger first: `90s`, `15m`, `1h30m`, `2d`. `validate` refuses anything else.
- **Where every matching file is too young the pipeline run succeeds and changes nothing.** That is not "no matching file", so it needs no `no_files: ok`.
- **A loaded file that is being written again is left too.** It is not compared with what was loaded, and stops no `append` pipeline, until it has settled.
- **Under `full`, and in a full refresh, the target is without the rows of a new file still settling** until a later run reads it.
- **A loaded file that is being written again holds what a run would replace.** Under `full`, and in a full refresh, that is the whole target: the run reads nothing and succeeds, since reading the others would replace every row without the rows that file gave. Under `group_replace` it is the file's group: no file of the group is read, its new files wait with it, and the other groups are read as ever. `plan` and the run warn with `held_while_settling`, naming the files that hold and counting those that wait, and a run reads the group, or every matching file, once they have gone unmodified for the settling time. A target that was dropped is held by nothing.
- **Under `group_replace` a new file still settling is no reason to read its group,** and a group that is read for another file is read without it, and again once it settles.
- **A file modified after the run listed it, and so not settled when it is read, fails the pipeline run** with the target untouched.
- **Without `settled_for` a run reads whatever is there.** It notices a file that changes while it reads it, and not one whose upload has stalled. A supplier who uploads under another name and then renames the file needs no settling time.
- **An [`ftp` source](#an-ftp-source) takes `settled_for` only where its server offers `MLSD`.** Any other server's listing does not say how old a file is, so `plan` blocks the pipeline and a run fails, with `settling_time_unknown`, before any file is fetched.

### File columns

What a file's name says, and which row of which file a row came from, are not in the rows. A file column holds it. Scoot adds none that you do not declare, and puts no load time and no run on a target's rows.

```yaml
files: "{region}/sales-{month}.csv"
format: csv
columns:
  month: {type: date, format: yyyy-MM}
  order_no: nvarchar(20)
  units: int
  source_file: {from: file_name}
  source_row: {from: row_number}
```

| File column | Declared by | Type |
|---|---|---|
| A name part | `{month}` in `files` | `nvarchar(450)`, exactly as matched, unless `columns` has an entry under its name |
| The file's name | An entry with `from: file_name` | `nvarchar(450)`, or any text type. The whole name under the root, with `/` between folders, as the list of loaded files has it |
| The row's number | An entry with `from: row_number` | `int`, or `bigint`. The record's place in its file from 1, the header not counted. Each file is numbered on its own |

`from: sheet_name` is for `format: excel`, and `validate` refuses it for any other format. It holds the name of the sheet the row was on, exactly as the workbook has it, as `nvarchar(31)` where its entry gives no type. In a workbook `from: row_number` is the row's own number on its sheet, as Excel shows it down the side: a title above the table and a row that was dropped are counted, so the numbers have gaps.

- **The entry of a name part takes `type`, `format` and `nullable`,** and no other key. The type is a text type; a whole number (`tinyint`, `smallint`, `int` or `bigint`), of digits alone, where `007` is 7; or `date`.
- **A `date` needs `format`,** one way the date is written in the name, in [the letters of `formats`](#how-a-columns-values-are-written) without a time. It may leave out the day, which is then the first of the month, or the day and the month, which is then 1 January: under `yyyy-MM`, `2026-11` is 2026-11-01. It is taken only as written there: ISO text beside it is not.
- **A name whose text does not fit fails the pipeline run** before anything is read, and blocks `plan` (`invalid_name_part`), naming the data file and the text. Every matching file is held to it, those already loaded included. Correct the name, or leave the file out with `except`.
- **An entry with `from` takes `type` and `nullable`,** and no other key. A file's name longer than its column fails the check before writing.
- **In the target** the data's columns come first, as listed, then the name parts in the pattern's order, and then the entries with `from`, as listed. Where an entry stands among the others changes nothing else. A file column may be NULL unless its entry says `nullable: false`.
- **The name must not be that of a column of the data.** `validate` refuses it where the pipeline lists both, and a file with a header of that name, listed or not, fails the pipeline run. Give the file column another name.
- **At least one column of the data is needed** beside them.
- **`clustered_index` may name any file column, and so may the `key` of a merge.** Of the file columns a `watermark` may name only a name part that is a date or a whole number. `group_by` may name any but the row's number, and a name part or the file's name there also [decides which files are read](#groups-of-files). `validate` refuses the rest.
- **`key: [source_file, source_row]`,** the file's name and the row's number, is a key for files that have none of their own. A changed file then replaces its rows by position: its third row takes the place of the third row it had, whatever order it is in. **The rows it no longer has stay in the target:** a file that comes again two rows shorter leaves its last two rows there. Where a corrected file must replace exactly its own rows, [`group_replace` by the file's name](#groups-of-files) is the strategy.
- **A file column added to an `append` pipeline later is NULL on the rows of loaded files,** and a changed pattern or `format` changes the value only for the files read from then on.

### Each file loads once

A folder that gains a file a day needs nothing declared: under `strategy: append` a pipeline run reads the matching files it has not loaded, and leaves the rest out. Scoot keeps a list of the loaded files of each target, with the SHA-256 of each file's bytes.

- **The name says which file it is, and the bytes whether it changed.** The name is the path under the root, compared exactly, case included. A matching file whose name is in the list, with the size and modified time it had when it was read, is a loaded file and is not opened.
- **A file whose size or modified time has moved is read once more, to hash it.** With the same bytes it is still a loaded file: nothing of it is loaded, and the list takes its new size and time. A file copied over itself or touched does not load twice.
- **A changed file stops an `append` pipeline** (`changed_file`) before its target is touched, and blocks `plan`: the rows of the old bytes are in the target, and an append cannot take them back. Nothing else of that run's files loads. Put back the bytes that were loaded, or run with `--full-refresh`.
- **A broken file need not stop the pipeline for ever.** `scoot files accept <pipeline> --file <name>` records it as loaded without loading it, and `scoot files forget` has a file loaded again. A run that reads every matching file reads an accepted one too. [Both, and what they leave in the target](operations.md#loaded-files-by-hand).
- **A new name is a new file,** also when its bytes are those of a loaded file. It is loaded, and the run warns with both names (`same_content_loaded`), unless the file has no rows. Two new files of one run with the same bytes are both loaded and warned of in the same way.
- **A loaded file that is gone from the source changes nothing.** Its rows and its place in the list stay, so a file put back does not load twice.
- **`full` reads every matching file on every run** and makes them the whole list. So does `--full-refresh` of an `append` or a `merge` pipeline: the target then holds the rows of the files that match now.
- **A run with nothing new succeeds, changes nothing and creates no target.** Its closing line says that the matching files are loaded already, or how many are [still settling](#a-file-still-being-written). `no_files: ok` is only for the case where nothing matches at all.
- **A new column does not read loaded files again.** It is added to the target, and their rows stay NULL there: `plan` and the run warn (`loaded_files_lack_column`). `--reread` fills them under `merge` and `group_replace`, and `--full-refresh` under `append`.
- **Another `format`, block or `columns` counts for the files read from then on.** Loaded files keep the rows they were read with, and the next run warns once (`reading_changed`). Another `files` pattern, or another name for the source, changes nothing of what is loaded.
- **The files may move.** After the source's kind, host or root changes the next run warns (`root_moved`) and hashes every matching file once: under the same names they are still loaded files. Under `append` a loaded file that has another name after the move stops the run (`loaded_file_renamed`). [What to do then](operations.md#file-sources).
- **A full refresh loses the rows of files that are gone.** `plan` and the run warn first, with the files and their rows (`loaded_files_gone`).
- **The list is never cut short.** It has no age limit and no size limit, and the retention period of the run record does not touch it.
- **A file that changes while scoot reads it fails the pipeline run** with the target untouched: its size and modified time must be the same after the read as before the hash. Run again once the file is whole.

### A merge over data files

`strategy: merge` with a `key` reads the matching files that are not loaded files, as `append` does, and it reads a changed file again, whole. Each row replaces the target's row of its key, so a corrected file corrects its rows.

**If two files may hold the same key, declare `duplicate_keys: newest` and a `watermark` from the start.** Without them one key in two files of one run fails the run. A pipeline that gets one file a day never meets that, and then a first load of a backlog, a run after some days without one, or a `--reread` reads many files at once and fails, though every daily run succeeds. The example declares both, with the day in the file's name as the watermark.

```yaml
source: sales_share
files: 'in/customers-{day}.csv'
format: csv
target: stg.customers
strategy: merge
key: [customer_no]
watermark: day
duplicate_keys: newest
columns:
  customer_no: nvarchar(20)
  name: nvarchar(200)
  day: {type: date, format: yyyy-MM-dd}
```

- **A changed file is read again whole,** with the new files of the run. The closing line counts changed files apart from new ones. A row the file no longer has stays in the target, with no warning: a merge deletes nothing but the rows it replaces.
- **Without `duplicate_keys: newest` the later read wins.** A changed file read again, or an old file that arrives late, puts its values over newer ones. `plan` and the run warn when a changed file is read again (`changed_file_read_again`), and the closing line says so too. And one key on two rows of one run's files fails the run, as for any merge: the message names the files the rows came from.
- **`watermark` says how old a row is, and nothing else.** It is a column of the data, or a name part that is a date or a whole number; it holds a whole or exact number, a date, or a date and time without a time zone. Loaded files already limit what is read, so it starts no read: no value of it is recorded, `status` shows none, `overlap` is refused, and `--sweep` has no effect.
- **Under `duplicate_keys: newest` a row from a data file never replaces a newer one.** Of the rows of one key in a run's files the one with the greatest watermark is loaded; two that tie for it fail the run. A row is left out when the target's row of its key has a greater value, and a row with an equal value replaces it, so a corrected file still corrects its own rows. The closing line counts the rows left out, those the target has a newer row of apart from the others. A row with no watermark value, or a date more than a day ahead of scoot's clock, fails the check, as for any merge that keeps the newest row. A date that comes from the file's name or the sheet's is the exception: a file named for a day still to come, a forecast or a period's end, loads, and its rows are the newest of their keys until a file of an equal or a later date has them. So a year mistyped in a file's name, `2062` say, keeps its rows as the newest of their keys until then.
- **Parquet files merge as CSV files do.** A watermark that is a column of a Parquet file needs no entry under `columns`: its type is the file's, and it must land as one of the types above.
- **One customer in each of 36 monthly files is ordinary.** With the month in the file's name as the watermark, the files may arrive in any order and the target ends with the newest row of each customer.

### Groups of files

January comes as two files, the second a day after the first. A run that read only the second would replace January with half of itself. So under `strategy: group_replace` a pipeline run reads whole groups of files:

```yaml
files: sales-{month}_*.csv
format: csv
strategy: group_replace
group_by: [month]
columns:
  month: {type: date, format: yyyy-MM}
  order_no: nvarchar(20)
  units: int
```

- **When one file of a group is new or changed, every matching file of that group is read again,** and the group's rows in the target are replaced. Loaded files of other groups are left out and not opened. A run with nothing new and nothing changed reads nothing.
- **The grouping columns that come from the file's name say which group a file is in:** a name part of `files`, or an entry with `from: file_name`. The type counts, so under `int` the files of `7` and `007` are one group, and text is compared as the target's database compares it: where case does not count there, `North` and `north` are one group.
- **With no such column in `group_by`, every matching file is one group.** All of them are read when one is new or changed. Scoot cannot know what a column of the data, a sheet's name or a row's number holds before it reads the file, so those never decide what is read. For a folder that keeps years of files, put the period in the pattern and group by it.
- **Group by the file's name to have a corrected file replace its own rows and no others:** `source_file: {from: file_name}` and `group_by: [source_file]`.
- **With every grouping column from the file's name, a group becomes exactly what its files hold.** A file corrected to hold no row, only its header, takes its old rows out of the target: its name says which group they are in. The same commit records the file as loaded with 0 rows. An empty file delivered by mistake does that too, and the closing line counts the rows deleted. A CSV file with no byte in it fails the pipeline run instead, unless the pipeline declares that its files have no header.
- **With any other column in `group_by`,** a column of the data or the sheet's name, what is replaced is each group present in what was read, as for [any group replace](reference/strategies.md). The rows of a value the files no longer hold stay, with no warning. A loaded file that gave rows and holds none now brings no group, and scoot cannot know which groups its old rows are in: they stay, and `plan` and the run warn with the file's name (`loaded_files_empty`). `--full-refresh` takes them out, unless no matching file holds a row: it fails on an empty extract.
- **A loaded file gone from the source leaves its group when the group is read again.** Until then its rows stay. When another file of the group is new or changed, the group becomes the files that match now, and the gone file leaves the list of loaded files in the same commit. `plan` and the run warn first (`loaded_files_gone`), with the number of files and of the rows they gave. So a supplier's folder that is emptied after each delivery does not suit a group that arrives in parts.
- **An accepted file is read when its group is read again,** because it may stand for rows the target holds. `plan` and the run warn first (`accepted_files_read`). One that still cannot be read fails the pipeline run with the target untouched.
- **After a change of the file pattern,** a loaded file whose name the new pattern does not read is in no group scoot can tell when a name part is in `group_by`. Its record stays in the list and there is no warning, also when a file under the new pattern replaces its rows. [`scoot files forget`](operations.md#loaded-files-by-hand) takes it out.

### How a CSV file is read

Nothing is guessed from the file. How it is split into records and fields is what [the csv block](#the-csv-block) says, or that block's defaults; every field is then read as text, and scoot converts each to its column's type by the rules below. This is what a column takes with nothing more declared; anything else needs a key ([below](#how-a-columns-values-are-written)).

| A column of type | Takes |
|---|---|
| `char`, `varchar`, `nchar`, `nvarchar` | The text as written, spaces kept. One longer than the type fails |
| `tinyint`, `smallint`, `int`, `bigint`, `decimal`, `numeric`, `money`, `smallmoney`, `float`, `real` | Digits, a `-` or `+` before them, one `.` as the decimal mark, and an exponent: `-1204.5`, `.5`, `1.5E-7`. A space may follow the sign. Nothing else without a key: no thousands mark, no currency sign, no brackets, no `%` |
| `date`, `datetime2(n)`, `datetime`, `smalldatetime`, `time(n)` | ISO text: `2026-12-27`, `2026-12-27 14:05:00`, with a `T` in place of the space if you like, and `14:05`. A closing `Z` is allowed and changes nothing. A time zone offset is refused |
| `bit` | `true`, `false`, `yes`, `no`, `y`, `n`, `1` or `0`, in any case |
| `uniqueidentifier` | Text in the form `8-4-4-4-12`, in either case and without braces: `0f8fad5b-d9cb-469f-a165-70867728950e` |

- **An empty value with no quotes is NULL.** A quoted empty value, or one of spaces only, is empty text in a text column and NULL in any other.
- **A number, a date and a yes or no ignore the spaces around them.** Text does not.
- **A decimal with more places than its column rounds half away from zero.** A whole-number column takes only a whole value: `1.0` and `1E3` fit, `1.6` does not. A value out of the type's range fails.
- **A `date` column drops a time,** a `time` column refuses a date, and a fraction of a second is read to seven digits and kept to six.
- **A value that does not fit fails the pipeline run,** and the target is left untouched ([below](#the-report-of-values-that-do-not-fit)).

### The csv block

```yaml
source: sales_share
files: exports/orders-*.csv.gz
format: csv
csv:
  delimiter: ";"
  skip_rows: 2
  encoding: latin-1
target: staging.orders
strategy: full
columns:
  order_no: nvarchar(20)
  net: {type: "decimal(18,2)", header: ["Net*", "Total ?"]}
  memo: {type: nvarchar(200), column: 7}
  discount: {type: int, optional: true}
```

These keys say how a file is split into records and fields. Each has a fixed default, so one left out is not a guess. The block also takes the keys of how values are written that hold for every column, and `null_words` ([below](#how-a-columns-values-are-written)).

| Key | Default | Rule |
|---|---|---|
| `delimiter` | `,` | One character, or the word `tab` |
| `quote` | `"` | One ASCII character, or the word `none` where a quote is a character like any other |
| `escape` | the quote, doubled | What stands before a quote that is part of a quoted value: one ASCII character, such as `"\\"` |
| `header_rows` | `1` | `1`, or `0` for a file with no header. A header is never several rows |
| `skip_rows` | `0` | How many lines stand above the header. A blank one counts, and a quote in one means nothing |
| `encoding` | `utf-8` | `utf-8`, `utf-16`, `latin-1` or `windows-1252`, which is what Excel on Windows saves a CSV file in. Any other is refused |

There is no key for comments, for the longest line or for trimming. A file whose name ends in `.gz` or `.zst`, in any case, is decompressed as it is read.

#### Finding a column in a CSV file

| Key of an entry | Rule |
|---|---|
| `header` | What the column's header reads, where that is not its name: a text, a pattern, or a list of either. `*` is any run of characters, `?` is one, and `~` before `*`, `?` or `~` makes it that character. Case, spaces, line breaks, `-` and `/` count for as little as they do in a name |
| `column` | The column's place in the file, from 1. Beside a header, both must hold |
| `optional` | `true`: a file may lack the column, which is then NULL |

- **`column` says which of two columns of one name is meant,** and reads a column that has no header. Where the column at that place has another header, the pipeline run fails.
- **With `header_rows: 0` every entry of a column of the data needs `column`,** and none may give `header`.
- **`optional` covers a column that is not there,** not one that has moved: a header found at another place than `column` says fails all the same.

#### Files that are odd, and files that fail

These are read:

- a byte-order mark, which is dropped;
- lines that end in LF or in CRLF, and any line break, delimiter or doubled quote inside quotes;
- blank lines, which are passed over and not counted as records. In a file of one column a line with no value is a blank line; write `""` for an empty text;
- empty fields past the last header, which are passed over;
- spaces around a quoted value, however many, which are not part of it. Spaces in a value with no quotes are;
- a header and no rows, which is a good file of no rows. So is a file of no bytes under `header_rows: 0`.

These fail the pipeline run with the target untouched. The error names the data file and, where the fault is in one, the record, counted from 1 below the header:

- a record with more or fewer fields than the header, or than the first record where there is no header;
- a quote that is never closed, and text after a closing quote;
- a byte that is not in the declared encoding, also in a column you do not load. Latin-1 has nothing at `0x80` to `0x9f`, so under `encoding: latin-1` a file in Windows-1252 fails at its first euro sign or curly quote, and the message names `encoding: windows-1252`, which reads those bytes. Windows-1252 itself gives no character to five bytes, `0x81`, `0x8d`, `0x8f`, `0x90` and `0x9d`, and a file that holds one fails;
- a file that mixes LF and CRLF outside quotes;
- a UTF-16 file with the high byte of each character first (big-endian) and no byte-order mark. With the mark it is read;
- a file of no bytes that should have a header, and one with fewer lines than `skip_rows`;
- a compressed file that is damaged or cut short;
- a record of more than 2,000,000 bytes, its line break counted. A quote that is never closed makes the rest of the file one record, and fails so in a large file.

No key drops, pads or sets aside such a record. A CSV file with no compression that was cut short at the end of a line cannot be told from a whole one.

### How a column's values are written

A file that writes `1.204,50`, `(9.00)`, `03/04/2026` or `J` says so in the pipeline, on the column or once for every column in the `csv` block. Scoot never takes such a value unasked: `1,200` is 1.2 in half of Europe.

```yaml
csv:
  decimal_mark: ","
  thousands_mark: "."
  formats: [d/M/yyyy, "d/M/yyyy H:mm"]
  null_words: ["-", n/a]
columns:
  order_no: nvarchar(20)
  net: {type: "decimal(18,2)", negative: [brackets], symbols: ["£"]}
  discount: {type: "decimal(9,4)", percent: true}
  ordered_on: date
  paid: {type: bit, yes: [J, ja], no: [N, nein]}
  worked: {type: "decimal(9,2)", duration: hours}
```

| Key | On a column of | Meaning |
|---|---|---|
| `decimal_mark` | a number | The one character before the fraction, in place of `.` |
| `thousands_mark` | a number | The one character between groups of three digits. It is taken only between groups of three, and grouped digits do not start with a `0`: `1,20` and `0,123` fail. `" "` is also the no-break and the narrow no-break space |
| `negative` | a number | A list of `brackets`, for `(9.00)`, and `trailing_minus`, for `9.00-`. A leading `-` is always taken |
| `symbols` | a number | A list of texts, such as `"£"` or `USD`, one of which is removed from either end, inside or outside the sign or the brackets: `-£5.00`, `£-5.00`, `(£5.00)` and `5.00 USD`. One that is not listed is never removed |
| `percent: true` | a number | `15%` is 0.15, and `0.15` is still 0.15 |
| `duration` | a number | `hours`, `minutes`, `seconds` or `days`. The text is read as `h:mm` or `h:mm:ss`, with a leading `-` and a fraction of a second allowed, and lands in that unit: `36:30` is 36.5 hours. A whole-number column takes only a whole number of the unit. Such a column takes no plain number and none of the keys above |
| `formats` | a date or a time | A list of the ways the value is written besides ISO text, in the letters of T-SQL's `FORMAT()` (below) |
| `yes`, `no` | `bit` | The words for each, in any case. Given together, they replace the whole set, `1` and `0` included, and share no word |
| `null_words` | the `csv` or `excel` block only | Texts that are NULL in every column, matched before anything else, with the spaces around them ignored and in any case. Not empty text, which is NULL already |

- **`decimal_mark`, `thousands_mark`, `negative`, `symbols` and `formats` may be given in the `csv` block, or in the `excel` block of a pipeline that reads workbooks,** for every column whose type takes them. A column's own key replaces the block's and does not add to it: `symbols: []` on a column takes none. A format with no date is passed over by a date column, and one with a date by a `time` column.
- **In a number a space may stand between any two of its pieces** (sign, bracket, symbol, percent sign, digits) and never inside the digits: `£ 124.00`, `15 %` and `( 5.00 )` fit where their keys are declared.
- **The letters of a format** are `d dd ddd dddd M MM MMM MMMM yy yyyy H HH h hh m mm s ss tt` and `f` to `fffffff`. `d`, `M`, `H`, `h`, `m` and `s` take one digit or two, and the doubled letters exactly two. `yy` is 20xx from 00 to 49 and 19xx from 50 to 99. `MMM`, `MMMM`, `ddd`, `dddd` and `tt` are English and ignore case; `MMM` is the three letters only, so `Sept` fails, and a weekday's name must agree with the date. `h` goes with `tt`, and `H` is the hour of 24. Any other text stands for itself, and letters go in quotes or after a backslash: `yyyy-MM-dd'T'HH:mm`.
- **A value that fits two formats with different results fails.** The order of the list never decides: under `[d/M/yyyy, M/d/yyyy]`, `27/12/2026` loads and `03/04/2026` fails. ISO text is always taken beside the formats, and counts as one of them.
- **`validate` refuses** a key on a column whose type cannot take it; a mark of more or less than one character; a `thousands_mark` equal to the decimal mark; `symbols: ["%"]`, for which there is `percent: true`; `yes` without `no`, or a word in both; an empty null word; and a format with a letter that is not known, with a time zone offset (`z`, `K`), with two runs of digits and nothing between them where the first may be one digit or two (`Hmm`, `dMyyyy`), or with part of a date and not its day, month and year (`MMM yyyy`): scoot invents no day.

### How a workbook is read

`format: excel` reads a sheet table from each `.xlsx` or `.xlsm` workbook: a header and the rows of data below it, wherever on the sheet they start. The `excel` block says which sheet or sheets, where on them to look, how deep the header is, and which rows are data. A workbook is laid out for a person, so scoot takes nothing for a row of data unasked.

```yaml
source: sales_share
files: branch-sales-*.xlsx
format: excel
excel:
  sheet: Sales ???-??
  every_row_has: [order_no, units]
  drop_rows: [Total *]
  ends_at: All shops
  null_words: ["-", "#N/A"]
columns:
  order_no: nvarchar(20)
  order_date: date
  channel: {type: nvarchar(20), optional: true}
  units: int
  net_sales: "decimal(18,2)"
target: staging.branch_sales
strategy: append
```

| Key of `excel` | Meaning |
|---|---|
| `sheet` | A sheet's name, or a pattern that exactly one sheet fits. Without it the sheet read is the one sheet of cells that is not hidden; hidden sheets are not counted, as a pattern does not count them. A workbook whose only sheet of cells is hidden reads that one. Two or more in sight, or none in sight and two or more hidden, fail the read: name the sheet |
| `sheets` | A pattern: every sheet that fits it is read, each as a sheet table of the same columns, and their rows are one file's. It may hold name parts, as `Budget - {department}`. Not with `sheet` |
| `excel_table` | The name of an Excel table (one made with Insert, Table): its cells are where scoot looks. The name is one in its whole workbook, so it says the sheet too, and `sheet` and `sheets` are not given with it |
| `named_range` | A defined name of the workbook: the cells it refers to are where scoot looks. It must refer to one block of one sheet's cells |
| `range` | Where on the sheet scoot looks: columns, as `B:J`, rows, as `4:20`, or cells, as `B4:J20`. At most one of `excel_table`, `named_range` and `range` is given |
| `password` | The password of an encrypted workbook, only ever as `{env: NAME}`. See [an encrypted workbook](#an-encrypted-workbook) |
| `header_rows` | How many rows the header is: 1 unless given, up to 10. `0` says the sheet table has no header, and every column is found by `column:` |
| `every_row_has` | Compulsory: a list of columns that every row of data holds. A row below the header with one of them blank fails the pipeline run, by its row number and the column, unless `drop_rows` drops it. An optional column cannot be listed |
| `drop_rows` | A list of texts. A row with a cell that reads like one is dropped, whichever column the cell is in, listed or not |
| `ends_at` | A text. The first row below the header with a cell that reads like it ends the table: that row and all below are not read. A sheet that never holds it fails the pipeline run |
| `ends_at_blank_row: true` | The table ends at the first blank row below a row of data. Not with `ends_at`. With neither, the table runs to the sheet's last row |
| `null_words`, `decimal_mark`, `thousands_mark`, `negative`, `symbols`, `formats` | As in the `csv` block ([above](#how-a-columns-values-are-written)) |
| `short_date` | How a text column shows a cell under Excel's short date, written in the letters of `formats` with a day, a month and a year and no time: `dd/MM/yyyy`. See [the number as shown](#the-number-as-shown) |

| Key of a column | Meaning |
|---|---|
| `header` | The column's header where it is not the column's name: a text, a pattern in Excel's wildcards, or a list of them for a header that changes from file to file |
| `column` | The column's letter on the sheet, as Excel names it: `H`, `AB`. With `header`, or the column's name, both must hold, which tells two columns of one header apart. On a column whose header cell is empty, or under `header_rows: 0`, the letter alone finds it |
| `optional: true` | A workbook whose header lacks the column still loads, and the column is NULL for its rows |
| `fill_down: true` | A blank cell takes the value of the nearest row of data above it that has one, as a sheet that writes a group's name once is read. A new value in a column clears those filled down to its right on the sheet: where a row starts a new region and its depot is blank, the depot is NULL and not the last region's |
| `heading_in` | The column is no cell of its row: it is the heading above the row's block. A heading is a row whose only filled cell, among the listed columns, is in the column named here. With `like`, only a text that fits that pattern is a heading. Without it every such row is one, a row of data that lost its other cells too: it is counted as a heading and `every_row_has` is never asked of it, so give `like` wherever the headings have a shape |
| `right_of` | The column is no cell of its row: it is the first filled cell to the right of the cell that reads like this text, in a row above the header. Every row of the sheet takes it |
| `serials: false` | On a date or a time: no stored number of the column is a date serial, so a number is read only as digits under `formats`, or fails |
| `short_date` | On a text column: the same as the block's, which it replaces for this column |

- **A text of `sheet`, `drop_rows` and `ends_at` is written in Excel's wildcards:** `*` is any run of characters, `?` is one, and `~` before either makes it that character. It must fit the whole of a cell's text or a sheet's name. Case does not count, nor the spaces around the text, and a run of spaces inside it is one space. So `Total` drops a row with a cell that reads `Total` and keeps an item called `Total Clean degreaser`, which `Total *` would drop.
- **A sheet named exactly is read even when hidden.** A pattern passes over hidden sheets, chart sheets and macro sheets, and must fit exactly one of the rest: none or two fails the pipeline run, listing the workbook's sheets. Naming a chart sheet or a macro sheet fails as not a sheet a pipeline can read.
- **The header is the first row that holds every listed column that is not optional,** each found by its header's name as [a CSV column is](#files). Rows above it, titles and notes, are passed over. Where no row holds them all, the pipeline run fails, naming the columns that are lost and the row nearest to a header. A header cell that holds a number, as a year or a date over its column does, is read as the cell shows it ([the number as shown](#the-number-as-shown)): `2026`, `Nov-26`, `Mon`. A cell scoot does not show, an error and a boolean are no header. Where every column is found by its letter alone no row can be told to be the header, and `validate` asks for a header on one of them or for `header_rows: 0`.
- **A header over several rows is read as one text for each column,** its rows joined top to bottom with ` / ` between them: `Year to date / Actual / £000`. A merged cell counts for every column it covers, once, and an empty cell adds nothing, so a column whose header is one cell merged down three rows is found by that cell's text alone. Write the joined text in `header`, with wildcards for what changes: `"* 20?? / Actual / £000"`. The header is `header_rows` rows together that hold every listed column, and where rows just below would do as well the lowest such rows are taken, so a title that repeats the header's top row is not mistaken for it. Scoot reads the sheet's merged cells in a pass of its own before the rows, only when `header_rows` is above 1.
- **`excel_table`, `named_range` and `range` narrow where scoot looks.** The header is still found, rows are still dropped by `drop_rows` and the table still ends by `ends_at`, inside those cells; a cell outside them is not there. One row is left out unasked: the totals row of an Excel table read by `excel_table`, which the workbook itself marks and Excel does not treat as data. It is counted as a dropped row under the rule `totals_row`. The same cells read by `range` or `named_range` have no totals row, since nothing says which row is one: drop it there by name. A `column:` letter is the sheet's own, not counted from the range's first column, and one outside the range fails. A named range that is local to a sheet is found when `sheet` names that sheet, or when the workbook holds one name of it.
- **Several tables on one sheet load as several pipelines,** each with its own `range`, Excel table or named range, and its own target.
- **Every workbook must satisfy the sheet rule on its own.** A workbook with no sheet that `sheets` fits fails the pipeline run by name, listing its sheets, as one does where `sheet` fits none or two. `sheets` passes over hidden sheets, chart sheets and macro sheets, and a sheet it fits must hold the table: each needs its header.
- **A name part of `sheets` is a column,** declared as [a name part of `files`](#file-columns) is: `nvarchar(450)` unless its entry gives a `type`, a `format` for a date and `nullable`. It stands in the target after the name parts of `files`. It is a row's, not a file's, so it never decides which files a `group_replace` reads. One name is used in `files` or in `sheets`, not both, and `sheet` takes no name part. A sheet's name that fits the pattern two ways fails, naming both readings.
- **A heading row is dropped unasked** and counted under `heading`. The heading above the first block may stand above the header. Rows take the heading nearest above them, and rows above the first heading take NULL. `fill_down` takes its value only from a row of data, never from a row that was dropped.
- **A rule about a sheet's rows looks at their cells,** so `every_row_has` and `heading_in` name columns found in the row: no file column, no name part, and no column of `heading_in` or `right_of`. `validate` says which it was. A `right_of` label that no row above the header holds fails the pipeline run.
- **Blank rows are dropped unasked, and so is the header where it is repeated,** as a sheet laid out for printing repeats it. A row is blank when every listed column is blank in it, and a cell is blank when it is not there or holds empty text or only spaces. A note beside the table does not make a blank row a row of data.
- **A row can take the name of its sheet and its own row number on it,** as [file columns](#file-columns): an entry with `from: sheet_name` or `from: row_number`. A header of the sheet that is the name of a file column of the pipeline fails the pipeline run.
- **A hidden row, a row a filter has hidden and a hidden column are loaded.** How a sheet is shown is not what it holds. [`scoot preview`](#preview-a-workbook) says which were.
- **The rows dropped are counted** on each file's log line, in all and for each rule: `blank`, `repeated_header`, `heading` where a column has `heading_in`, `drop_rows: <text>` for each text, and `totals_row` where an Excel table has a totals row. Rows above the header and below the table's end are not counted, and the counts of a workbook's sheets are added together.

A cell holds a stored value of a kind, and scoot converts that, not what the cell shows:

| A cell that holds | Loads as |
|---|---|
| Text | The text, converted as a CSV field of the same text is, by the same keys. In a text column the spaces around it are dropped |
| A number, in a number column | The number, as Excel would show it in full: its first 15 significant digits. A whole-number or `decimal` column refuses a number of 16 digits or more, which Excel itself cannot hold |
| A number, in a date or time column | A date serial, counted in the workbook's own date system, 1900 or 1904. Day 0 and day 60 of the 1900 system, which are no dates, fail. `serials: false` turns this off. A number of digits that fits one of the column's `formats`, such as `20261227` under `yyyyMMdd`, is read that way, and a number that is both a serial and such digits, with different results, fails |
| A number, in a column with `duration` | The stored fraction of a day in the column's unit, where the cell has a time format such as `[h]:mm`. Any other number fails |
| A number, in a `bit` column | 1 or 0, nothing else |
| A number, in a text column | [The number as shown](#the-number-as-shown): the text the number makes under its cell's number format, such as `0010442` for 10442 under `0000000` |
| TRUE or FALSE | A `bit`, or the text `TRUE` or `FALSE` in a text column. It fails in any other |
| A date written as ISO text by a strict workbook | A date or a time. In a text column, the date as its cell's number format shows it |
| An error, such as `#N/A` | A failure, unless the error is one of `null_words`, where it is NULL |
| A formula | The value Excel saved with it, as any other cell. A formula with no saved value fails: open the workbook in Excel and save it |
| Nothing | NULL |

- **A null word is matched against a number as its plain digits,** so `null_words: ["0"]` makes a stored 0 NULL in every column. It is never matched against the number as shown: a 0 that an accounting format shows as `-` loads as the text `-` in a text column, and is not NULL where `-` is a null word. The words are the whole block's, and no column has null words of its own.
- **A file that is no workbook fails the pipeline run,** and so does one that is cut short and an `.xls` or `.xlsb` file, each by name. The target is untouched.

#### An encrypted workbook

A workbook that asks for a password when it is opened is encrypted. Give the password in the `excel` block, as a reference to an environment variable:

```yaml
# pipelines/people/payroll.yaml
source: people_share
files: payroll-{month}-protected.xlsx
format: excel
excel:
  password: {env: PAYROLL_WORKBOOK_PASSWORD}
  every_row_has: [emp_no]
  drop_rows: [Total]
```

```
export PAYROLL_WORKBOOK_PASSWORD='Harbour-Lane-26'
```

- **The password is a secret, like a source's.** A literal is refused. `scoot validate` lists the variable with the project's others, `scoot doctor` checks that it is set (`env_var_set`), and its value is replaced with `***` in everything scoot prints. It is never written to scoot's records.
- **The value is used to the byte.** A space or a line break at its end is part of the password, and the workbook then does not open. A secret read from a mounted file often ends in a line break: take it off where the variable is set.
- **A run refuses the variable unset or empty before it reads anything,** as it does a source's: `the environment variable PAYROLL_WORKBOOK_PASSWORD must be set and not empty`. Only a selected pipeline's variable is needed.
- **One password opens every workbook of the file set.** A workbook it does not open fails the pipeline run.
- **A workbook that is not encrypted is read as it is,** with a password declared or without.
- **With no `password`, scoot tries the fixed password Excel itself uses** for a workbook that is encrypted and opens without a prompt, which is what protecting a workbook's structure can leave. Such a workbook needs no key. A declared password that does not open a workbook is followed by that fixed password before the run fails, so a file set under one `password` may hold such a workbook too.
- **Both of Excel's schemes are read:** the one Excel 2007 writes and the one every later Excel writes, Excel for Mac included. The workbook is decrypted in memory and never written to disk, so an encrypted workbook takes about twice its size in memory. One over 1 GiB is refused. **Its rows are not written to disk either:** a pipeline that declares `excel.password` is run, previewed and drafted with nothing spilled to `SCOOT_TEMP_DIR`, so its rows must fit in memory with the load, and a pipeline run they do not fit in fails with `extract_failed`, or at the stage that ran out, with a message that says to raise `SCOOT_MEMORY_LIMIT`. What the operating system writes to its swap is outside scoot. A pipeline that declares no `password` and whose workbook opens with Excel's fixed one is run as any other: its rows may be spilled.
- **Protecting a sheet or a workbook's structure is not encryption** where the workbook still opens without a password: it is read like any other.

A workbook that does not open fails the pipeline run with `extract_failed`, and the target is untouched. There are four ways, each with its own sentence after the data file's name:

| What is wrong | The failure says |
|---|---|
| The pipeline declares no password | `the workbook is encrypted, and no password is declared for it: excel.password declares one, as {env: NAME}` |
| The password is not the workbook's, or the variable's value ends in a line break or a space, as a secret mounted from a file often does | `the workbook is encrypted, and the declared password does not open it: the value of excel.password's variable is used as it is, and a line break or a space at its end is part of it` |
| The workbook is encrypted some way scoot does not read, such as rights management or the RC4 of old Office versions | `the workbook is encrypted by a scheme scoot does not read:` and the scheme's name |
| The file is damaged or cut short | `the encrypted workbook is damaged, in` the place, and what was found there |

`scoot preview` reports each of the four in the same words, and opens a workbook with the same password, also where the pipeline declares no columns yet.

#### The number as shown

A text column loads, from a cell that holds a number, the text the number makes under the cell's number format. Excel has no single answer for what a cell shows: the same workbook shows `12/27/2026` on one machine and `27/12/2026` on another. Scoot renders the number itself, one fixed way, so a pipeline run loads the same text wherever it runs, and it fails where the workbook leaves the reading to the machine that opens it.

| The cell's number format | A text column loads |
|---|---|
| A format with a code, such as `0000000`, `#,##0.00` or `d mmm yyyy` | The number as the code is written, with `.` and `,` as the code has them and month and weekday names in English: `0010442`, `1,200.50`, `2 Nov 2026` |
| General, or none | The stored number in plain digits, at its first 15 significant digits, whatever the column's width: `9312350001234`, where a narrow cell shows `9.31235E+12`. An exponent appears only for a number of more than 20 digits before or after the point |
| Excel's short date, the built-in formats 14 and 22 | A failure that names the cell, until `short_date` says how the date is written. Format 14 is then shown as `short_date`, and format 22 as that date, a space and the time as `H:mm` |
| Excel's long date or time, a format with the tag `[$-F800]` or `[$-F400]` | A failure that names the cell, with `short_date` or without |
| A format scoot cannot show exactly | A failure that names the cell and the format: a fraction (`# ?/?`), a `[DBNum]` format, an era year, a month or weekday name under a tag of a language other than English, and a built-in format that Excel shows by the viewer's language or currency (ids 5 to 8, 27 to 36, 42, 44 and 50 to 58) |

```yaml
excel:
  every_row_has: [order_no]
  short_date: dd/MM/yyyy
columns:
  order_no: nvarchar(10)                               # 10442 under 0000000 loads as 0010442
  raised: nvarchar(10)                                 # a short date loads as 02/11/2026
  logged: {type: nvarchar(20), short_date: d.M.yyyy}   # this column's own: 2.11.2026 12:00
  despatched: date                                     # a date column takes the cell whatever its format
```

- **A date column takes the cell whatever its format,** and a number column the stored number. `short_date` is for a column you want as text. Only a text column takes it, and `validate` refuses it on any other, on a CSV column, and where it holds a time or lacks a day, a month or a year.
- **A format the workbook defines itself is shown as its code is written,** even when the code is the one a built-in format has: a custom `mm-dd-yy` loads `11-02-26`. Only the built-in formats 14 and 22 are the short date of whoever opens the workbook.
- **Padding and fill show nothing, and the text is trimmed.** The `_` and `*` of an accounting format add no character, so a cell that shows ` $1 ` loads `$1`.
- **A format that hides the value loads empty text,** not NULL: a zero under `0;;;@`.
- **A negative number that rounds to zero keeps its sign,** `-0.00`, and serial 60 of the 1900 date system shows `29/02/1900` under a date format. A negative number under a date format fails, where Excel shows `########`.
- **None of this has been compared with Excel itself yet:** the texts scoot is held to are Excel's as the authors of another library recorded them, and cases worked out by hand from the rules. [What is tested](operations.md#what-is-tested-of-file-sources). Look at a column of an unusual format with `scoot preview` before you rely on it.
- **Only a number is shown through its format.** A cell of text loads its text, and TRUE or FALSE loads as that word.
- **The texts of `drop_rows`, `ends_at`, `like` and `right_of` are matched against a cell of text, and against a boolean and an error as shown** (`TRUE`, `#N/A`), as a null word is, so `drop_rows: ["#N/A"]` drops a row that holds that error. They are not matched against a number or a date, which is not read as its cell shows it.
- **[`scoot preview`](#preview-a-workbook) shows each number as a run would load it,** and marks a cell under Excel's short date, long date or time.

### The report of values that do not fit

A pipeline run converts every column of every file of the file set before it fails, so one run tells you all of it. For each column it gives how many values did not fit and the first five in the order of the files, each by its data file, its record, the value and the reason. Records are counted from 1 below each file's header, or from the file's first record under `header_rows: 0`.

```
3 values of the 2 data files read do not fit the types their columns declare. net: 2 values do not fit decimal(18,2). sales-11.csv, record 42: "1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: ",". sales-12.csv, record 7: "(9.00)" is in brackets; declare negative: [brackets]. ordered_on: 1 value does not fit date. sales-11.csv, record 3: "03/04/2026" is not ISO text, as 2026-12-27, 2026-12-27 14:05:00 and 14:05 are; declare formats: ["d/M/yyyy"] or formats: ["M/d/yyyy"].
```

- **Where a key would have made the value fit, the message names it,** after `declare`. Scoot finds it by reading the value again with the key, so a key is named only when it works. Where two would, both are named with `or` between them, and which is right is yours to say: `03/04/2026` is a day in March or in April.
- **A value longer than its column, or outside its type's range, is reported here** with the rest, and so is a NULL in a column declared `nullable: false`: an empty value, a null word, a value of spaces, or every record of a file that lacks the column where it is `optional`. The check before writing cannot name a record, so these are found while the file is read.

A value of a workbook is named by its data file, its sheet and its cell: `branch-sales-11.xlsx, sheet "Sales Nov-26", H42: "five" is not a number`. A row without a column of `every_row_has` is named by its row number and the column only, the first five of them, since such a row is often a total.

The error holds values from the file, so do not paste it into a tracker when the file's data is not yours to share.

### Preview a workbook

`scoot preview <pipeline>` goes through a workbook's sheets row by row and says what became of each row, before you load anything. It reads the newest matching workbook, or the one `--file` names as scoot lists it under the root, from its fetched copy where the source is remote. It needs only the source: no environment is connected to, and nothing is written.

```
$ scoot preview branch_sales
Preview of branch_sales: the excel file branch-sales-11.xlsx on the source sales_share.

  COLUMN      DECLARED       LANDS AS
  region      nvarchar(20)   nvarchar(20)
  order_no    nvarchar(20)   nvarchar(20)
  order_date  date           date
  units       int            int
  net_sales   decimal(18,2)  decimal(18,2)
  source_row  -              int            from the file: the row's number on its sheet

Sheet "Sales Nov-26": 3 rows of data read. The header is row 3. The table ends after row 10, at the text of ends_at.
Rows dropped, by rule: blank 1, heading 2, drop_rows: Total * 1.

  Where its columns are:
    region      -  -             the heading above, in order_no
    order_no    A  "Order No"
    order_date  B  "Order Date"
    units       C  "Units"
    net_sales   D  "Net Sales"
  Headed and not loaded: "Buyer's note" (E).
  Hidden in the workbook, and loaded as any other: row 6.

  Row by row, each value as the sheet stores it and as it becomes:
    row 1: above the header
    row 3: the header
    row 4: a heading, "North", for region
    row 5: read
        region      A4  "North"             North
        order_no    A5  "S-0001"            S-0001
        order_date  B5  46328 (dd/mm/yyyy)  2026-11-02
        units       C5  12                  12
        net_sales   D5  54.505000000000003  54.51       rounded
    row 6 (hidden): read
        region      A4  "North"                      North
        order_no    A6  "S-0002"                     S-0002
        order_date  B6  46329.75 (dd/mm/yyyy hh:mm)  2026-11-03    its time was dropped
        units       C6  "three"                      does not fit  "three" is not a number written as digits, with a sign before them, one point and an exponent at most
        net_sales   D6  18.989999999999998           18.99
    row 7: dropped by drop_rows: Total *:  A7 "Total North"  C7 15  D7 73.495000000000005
    row 8: blank
    row 9: a heading, "South", for region
    row 10: read
        region      A9   "South"             South
        order_no    A10  "S-0003"            S-0003
        order_date  B10  46330 (dd/mm/yyyy)  2026-11-04
        units       C10  46330 (dd/mm/yyyy)  46330       the cell is formatted as a date, and its stored number landed
        net_sales   D10  7                   7.00
    row 11: the end, by ends_at:  A11 "All shops"  C11 16  D11 80.495000000000005
    row 12: below the end

A run would fail:
  1 value of the data file branch-sales-11.xlsx does not fit the types its columns declare. units: ...
```

- **The pipeline's columns come first,** each with its type, and the [file columns](#file-columns) marked `from the file`. Then each sheet the pipeline reads, in the workbook's order.
- **Each sheet says where it found every column:** its letter and its header, joined ` / ` over a header more than one row deep, or that it takes the heading above, the cell beside a label, or is not on the sheet. The headed columns you do not load are named, and so are the hidden rows and hidden columns that were loaded: they load as any other.
- **Every row is said, in the sheet's order:** above the header, the header, read, dropped and by which rule, a heading and the column that takes it, blank, a row without a column of `every_row_has`, the end and why, below the end. Rows next to each other that became the same are one line. A row that is neither data nor blank shows its cells as the workbook stores them, so you can see what a `drop_rows` text matched. Rows above the header are not counted among the rows dropped.
- **Each value of a row of data is shown as the sheet stores it and as it becomes,** by its cell: text in quotes, a number as stored with its number format beside it. In a text column what it becomes is [the number as shown](#the-number-as-shown), as a run loads it: `A5  10442 (0000000)  0010442`. A number in a row that is not data, and in the stored cells of a workbook with no columns declared, has what its cell shows beside its format, `46328 (mmm-yy, shown as "Nov-26")`, and none where scoot does not show it. A value filled down, a heading and the cell beside a label show the cell they came from, on a row above.
- **Four marks:** `rounded`, `its time was dropped`, a cell formatted as a date whose stored number landed in a number column, and a cell whose format shows by the viewer's settings (Excel's short date, formats 14 and 22, and the long date and time of `[$-F800]` and `[$-F400]`).
- **A value that does not fit is worded as a run words it,** and what a run would fail on is given last in the run's own words: a lost column, a table whose end is not found, values that do not fit, and a workbook that is damaged or over a limit, with the sheet's name beside the part's, or [encrypted and not opened](#an-encrypted-workbook). The rows are shown as far as the read got.
- **The values of the first 20 rows of data are shown,** counted over the workbook. `--records 100` shows those of the first 100, and `--all-records` of every one. Every other row is still said, whatever is shown: above the header, the header, dropped, a heading, blank, the end and below it, with rows next to each other that became the same as one line. The rows of data without their values are said as `read, and not among the rows shown`, the preview ends by saying how many are shown, and the whole workbook is still read and converted. Every value shown is held in memory, so `--all-records` of a long sheet takes time and memory.
- **`--table` shows the table instead:** a line for each row of data with what its values became, what there is to say of any of them, and then the rows not read, by reason, with their row numbers. `--format json` holds both in one document, with or without it.

```
$ scoot preview branch_sales --table
...
  The table:
    ROW  region  order_no  order_date  units         net_sales
    5    North   S-0001    2026-11-02  12            54.51
    6    North   S-0002    2026-11-03  does not fit  18.99
    10   South   S-0003    2026-11-04  46330         7.00

  Of its values:
    net_sales, row 5 (D5): rounded
    order_date, row 6 (B6): its time was dropped
    units, row 6 (C6): "three" is not a number written as digits, with a sign before them, one point and an exponent at most
    units, row 10 (C10): the cell is formatted as a date, and its stored number landed

  Rows not read, by reason:
    above the header               row 1
    a heading, for region          rows 4, 9  A4 "North"
    dropped by drop_rows: Total *  row 7      A7 "Total North"  C7 15  D7 73.495000000000005
    blank                          row 8
    the end, by ends_at            row 11     A11 "All shops"  C11 16  D11 80.495000000000005
    below the end                  row 12
```

**With no `columns` in the pipeline file, preview shows the cells as the workbook stores them:** every sheet, or the ones an `excel` block with `sheet`, `sheets`, `excel_table`, `named_range` or `range` picks, each row with its cells. That is where to look before you write the declaration, and the preview ends by naming [`scoot suggest`](#draft-a-workbooks-declaration), which drafts it from those cells. `validate` still refuses such a pipeline and no run reads it; only preview lets it through, and only for a workbook.

```
$ scoot preview branch_sales --records 4
Preview of branch_sales: the excel file branch-sales-11.xlsx on the source sales_share.

The pipeline declares no columns, so these are the cells of its sheets as the workbook stores them.

Sheet "Sales Nov-26": 10 rows hold a cell.
    row 1:  B1 "Branch sales, November 2026"
    row 3:  A3 "Order No"  B3 "Order Date"  C3 "Units"  D3 "Net Sales"  E3 "Buyer's note"
    row 4:  A4 "North"
    row 5:  A5 "S-0001"  B5 46328 (dd/mm/yyyy)  C5 12  D5 54.505000000000003  E5 "x"

The first 4 rows that hold a cell are shown, of 10. --records N shows the first N, and --all-records every one.

scoot suggest branch_sales drafts the pipeline's excel block and columns from these cells, for you to check.
```

### Draft a workbook's declaration

`scoot suggest` reads a workbook and prints a draft of its pipeline file, and under it the preview of what a pipeline run would read through that draft. It writes no file: copy the draft from the terminal, or send it to a file yourself.

```
$ scoot suggest branch-sales-11.xlsx --table
# A draft by scoot suggest from branch-sales-11.xlsx, sheet "Sales".
# Every line is a guess, made once: check it against the preview below.
source:
files: branch-sales-11.xlsx
format: excel
excel:
  every_row_has: [customer]  # filled on every row of data in this file
  drop_rows: [Total]
columns:
  order_no: nvarchar(10)
  customer: nvarchar(30)
  units: int
  net_sales: float
  ordered: date
target:
strategy:

What a pipeline run would read through this draft, once its source, target and strategy are filled in:

Preview of draft: the excel file branch-sales-11.xlsx on the source folder.

  COLUMN     DECLARED      LANDS AS
  order_no   nvarchar(10)  nvarchar(10)
  customer   nvarchar(30)  nvarchar(30)
  units      int           int
  net_sales  float         float
  ordered    date          date

Sheet "Sales": 2 rows of data read. The header is row 3. The table ends at row 6, where the sheet ends.
Rows dropped, by rule: drop_rows: Total 1.

  Where its columns are:
    order_no   A  "Order No"
    customer   B  "Customer"
    units      C  "Units"
    net_sales  D  "Net Sales"
    ordered    E  "Ordered"

  The table:
    ROW  order_no  customer         units  net_sales  ordered
    4    A-1001    Quill & Sons     40     212        2026-11-02
    5    A-1002    Larkfield Mills  15     79.5       2026-11-03

  Rows not read, by reason:
    above the header             row 1
    dropped by drop_rows: Total  row 6  A6 "Total"  C6 55  D6 291.5 (#,##0.00, shown as "291.50")
```

**The draft is a guess, and the only one scoot makes.** A run never guesses: it reads what the pipeline file declares. So check the draft against its preview before you keep it, and correct it by hand. On the generated workbooks scoot is tested with, about half the drafts of a table read it wrongly. What it most often gets wrong:

- **A summary row that does not say "Total"** is read as a row of data: a row of counts, a subtotal with a name of its own, a last row for all of something. So is a row that does say "Total" where it fills every column of the table, since a row of data can begin with that word. Add its text to `drop_rows`, or end the table there with `ends_at`.
- **Rows below the table**, such as a note or a sign-off, with no end guessed. The preview then says a run would fail on a row that lacks the `every_row_has` column: add `ends_at_blank_row: true` or `ends_at`.
- **Numbers with a decimal comma** are not guessed: declare `decimal_mark` and `thousands_mark`.
- **A column that is whole numbers in this file** is drafted as `int` though next month's file may hold a fraction, a number with decimals is drafted as `float` where you may want `decimal`, and a text column is as wide as this file's longest value, rounded up.
- **What other files hold.** The draft is of one workbook. A column that only other months' files have, a header that is spelled another way there, and a sheet name that changes are yours to add, with `optional`, a list under `header`, and a wildcard in `sheet`.

The comments in the draft say where a guess is weak: a column with no header, two columns of one header, a date that could be day first or month first, a value that does not fit its column, another table on the sheet. The names of the columns come from the headers; rename them freely, and add `header:` with the sheet's text when you do.

**What to give it.** `scoot suggest FILE` takes the path of an `.xlsx` or `.xlsm` file and needs no project. `scoot suggest PIPELINE` takes a pipeline that has a `source`, `files` and `format: excel` and need have no more: it drafts from the newest matching workbook, as preview reads it, and keeps the pipeline's `files` and its `except`, so a workbook the pipeline leaves out is not drafted from. An argument with a file extension or a folder in it is a path; any other is a pipeline's name, which holds no dot and no slash. The draft of a file given by its path is of that file and no other: a `*`, `?`, `~`, `{` or `}` in its name is written with `~` before it in the draft's `files`, so that it stands for itself, and a file whose name is not UTF-8, which no pipeline file can spell, is refused. An encrypted workbook is drafted from through a pipeline with its [`excel.password`](#an-encrypted-workbook) declared, or by its path with `--password-env NAME`, the name of the environment variable that holds its password: either way the variable must be set, the password itself is never given on the command line, and the draft declares the key.

**Where the table is,** when the guess looks in the wrong place:

| Flag | What it says |
|---|---|
| `--sheet NAME` | The sheet to draft from. Without it, the first sheet that seems to hold a table; the draft's comments name the others. |
| `--range CELLS` | The cells to look in, as `B:J` or `B15:D28`, for a sheet with several tables. The draft declares it as `range`. |
| `--header ROW` or `--header FIRST:LAST` | The header's row on the sheet, as `3`, or its first and last rows, as `3:4`, when the guess takes a title or a row of data for the header. |

The preview under the draft shows the values of the first 10 rows of data and of the last 5 of each sheet, so that a summary row at the foot of a long table is in sight: the draft drops a row only where it is told apart from data, and the foot is where a total that was not stands. `--records N` shows the first N in place of 10, `--all-records` every row, and `--table` shows the table, as on `scoot preview`. The guess is made from the first 1,000 rows of each sheet that hold a cell; the preview reads the whole workbook.

**The draft's `source`, `target` and `strategy` are blank,** so `validate` refuses it as it stands, with one problem for each. Fill them in, and the draft is a pipeline file.

### Preview a CSV file

`scoot preview <pipeline>` shows what scoot would read from a CSV file before you load anything. It reads the newest matching file, or the one `--file` names as scoot lists it under the root. It needs only the source: no environment is connected to, and nothing is written.

```
$ scoot preview orders
Preview of orders: the csv file exports/orders-2026-11.csv on the source share.

  COLUMN      IN THE FILE      POSITION  DECLARED      LANDS AS
  order_no    Order No         1         nvarchar(20)  nvarchar(20)
  net         Net              2         decimal(9,2)  decimal(9,2)
  ordered_on  Ordered On       3         date          date
  month       (from the file)  -         date          date          its name gives 2026-11-01
  source_row  (from the file)  -         -             int           the record's number

Not loaded, as the pipeline's columns leave it out: Comment (the 4th).

Its 2 records, each value as the file has it and as it becomes:

  record 1
    order_no    "A-0001"               A-0001
    net         "12.505"               12.51       rounded
    ordered_on  "2026-11-02 14:05:00"  2026-11-02  its time was dropped

  record 2
    order_no    "A-0002"      A-0002
    net         "1,204.50"    does not fit  "1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: ","
    ordered_on  "2026-11-03"  2026-11-03

A run would fail:
  1 value of the data file exports/orders-2026-11.csv does not fit the types its columns declare. net: ...
```

- **The columns come first:** each one you list, with the header and the position it was found at, then the [file columns](#file-columns), marked `(from the file)`. A listed column the file lacks says so, and the columns not loaded are named under the table, so a renamed header is seen at once.
- **Each value is shown as the file has it, in quotes, and as it becomes.** `-` is a value that is not there, and `NULL` what becomes of it. A value over 60 characters is cut; `--format json` has it whole.
- **`rounded` marks a value with more digits than its type holds,** and `its time was dropped` a `date` whose text has a time other than midnight.
- **A value that does not fit is worded as a run words it,** with the key to declare where one would have made it fit. A malformed record is reported as a run reports it, and no record is then shown.
- **The first 20 records are shown.** `--records 100` shows the first 100, and `--all-records` every one. The whole file is still read, and what a run would fail on is still reported for all of it. Every record shown is held in memory, so `--all-records` of a large file takes time and memory.

### Parquet files

```yaml
# pipelines/sales/events.yaml
source: sales_share
files: events/{month}/*.parquet
format: parquet
target: staging.events
strategy: append
```

A Parquet file states its columns and their types, so the pipeline need not. **With no `columns`, every column of the files loads,** in the order the first file has them, each under the type its file states:

| The file states | The target column is |
|---|---|
| BOOLEAN | `bit` |
| INT8, INT16 | `smallint` |
| INT32 | `int` |
| INT64 | `bigint` |
| UINT8 | `tinyint` |
| UINT16 | `int` |
| UINT32 | `bigint` |
| UINT64 | `decimal(20,0)` |
| FLOAT16, FLOAT | `real` |
| DOUBLE | `float` |
| DECIMAL(p,s) of at most 38 digits | `decimal(p,s)` |
| DATE | `date` |
| TIME | `time(6)`, or `time(7)` from nanoseconds |
| TIMESTAMP | `datetime2(3)`, `(6)` or `(7)` by its unit; an INT96 timestamp as `(6)` |
| TIMESTAMP adjusted to UTC | `datetimeoffset` of the same precision, at `+00:00` |
| STRING, ENUM, JSON | `nvarchar(4000)`, with the warning `unknown_string_length` |
| BYTE_ARRAY with no other type | `varbinary(8000)`, with the same warning |
| FIXED_LEN_BYTE_ARRAY(n) | `binary(n)`, or `varbinary(max)` past 8,000 bytes |
| UUID | `uniqueidentifier` |

```yaml
columns:
  id: {nullable: false}
  net: "decimal(18,2)"
  note: {type: nvarchar(200), optional: true}
  region: {optional: true}
  placed_at:
```

- **Where `columns` is given it is the whole table,** as for any data file: a column of the files that is not listed is not loaded, and the target has the listed columns in the listed order. An entry may leave its type off, as `placed_at:` does, and the column then lands under the type its file states.
- **A `type` is a [column override](reference/target.md#column-overrides).** The file's value is converted to it as a database pipeline's is, not as CSV text is: a `DOUBLE` under `decimal(18,2)` is rounded, and a timestamp under `date` drops its time. A value that does not convert fails the pipeline run, naming the data file, the record counted from 1 and the value. A value too long for a declared `nvarchar(200)` fails the check before writing.
- **Every column may be NULL,** unless its entry says `nullable: false`. Whether the file marks a column REQUIRED is ignored: the next file may not.
- **`optional: true` lets a file lack the column,** which is then NULL for that file's rows. Without it a listed column a file lacks fails the pipeline run. An optional column listed with no type must be in at least one file of the run, or nothing says what type it is.
- **[File columns](#file-columns) are declared as for any data file,** and stand after the file's own. A name part needs no `columns`. An entry with `from` needs it, and `columns` is then the whole table: list the columns of the data too, each by its name alone where its file's type will do. The row's number is the record's place in its file, from 1.
- **`header`, `column` and the keys of how a value is written are refused:** they are for a file that states no types.
- **A column is found by its name whatever the case.** Any name may be loaded, `file_row_number` included. Two columns of one file whose names differ only by case fail the pipeline run if the name would be loaded; leave it out of `columns` and it is in nobody's way.
- **The files of one run must agree.** Before any row is read scoot compares the footers of the run's files by column name. A column that some files lack, or whose type differs between two files, fails the pipeline run and blocks `plan` (`files_differ`), naming the column and two files. Scoot widens nothing: an `INT32` in one file and an `INT64` in the next differ. List the column as `optional` where files lack it, give it a `type` where the files state different ones, or leave it out of `columns`. A column with a `type` is not compared.
- **A type with no SQL Server type is refused** by `plan` and `run` (`refused_type`), naming the column: a list, a struct, a map, an interval, a time adjusted to UTC, a decimal of more than 38 digits and any type not in the table. Giving it a `type` does not help. Write `columns` and leave it out. **A file with a BSON column cannot be read at all,** whatever `columns` lists, and the failure names the file.
- **Text and bytes have no length in a Parquet file.** They land as `nvarchar(4000)` and `varbinary(8000)` with the warning `unknown_string_length`, and a longer value fails the check before writing. Declare a `type` to give the column its own length, or `nvarchar(max)`.
- **A timestamp adjusted to UTC lands as `datetimeoffset` at `+00:00`.** Scoot reads the file with its DuckDB's time zone set to UTC, so the machine's zone changes nothing. Under a declared `datetime2` it lands as the UTC time. A timestamp not adjusted to UTC is a `datetime2` with the digits the file has.
- **A nanosecond value finer than 100 ns is cut to 100 ns,** since `datetime2(7)` and `time(7)` hold no more: `05:06:07.123456789` lands as `05:06:07.1234567`, as a fraction is cut in every other read. A coarser `type` that is declared is converted to, and rounds.
- **`plan` reads the footers and no row.** When every listed column has a `type`, it reads no file at all, and then only a run meets a file that lacks a column. Otherwise it reads the footers of every file a run would read, and its header says how many files and bytes it read.
- **`scoot preview <pipeline>` shows one file's columns and types beside what the pipeline declares:** the newest matching file, or the one `--file` names. [File columns](#file-columns) are marked as from the file, with what its name gives them. With `--all-files` it compares the footers of every matching file. It needs only the source: no environment is connected to, and nothing is written.

Not tested: a file written by Spark, and a Parquet file loaded by `scoot.exe`. Files written by DuckDB are read in the tests, on Windows too, and files written by pyarrow and pandas were loaded once, by hand. [What is tested of file sources](operations.md#what-is-tested-of-file-sources).
