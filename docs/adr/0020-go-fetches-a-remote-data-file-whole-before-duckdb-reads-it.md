# Go fetches a remote data file whole before DuckDB reads it

File sources are of four kinds: `local`, `sftp`, `ftp` and `s3`. For the three remote kinds scoot's own Go code fetches each data file whole to a fetched copy on the machine the run is on, and the format reader (DuckDB's built-in CSV and Parquet readers, or excelize) reads the copy. A `local` data file is read where it is. So the rule ADR 0007 leaves standing holds: the DuckDB scoot embeds never installs or loads an extension.

The alternative was DuckDB's own `httpfs` extension for S3, with Go for SFTP and FTP, which DuckDB cannot reach. ADR 0007's signature problem did not rule it out: in a DuckDB that was not scoot's, on Linux, `httpfs` loaded by path and from a copied directory with signature checks on. It was turned down for these reasons:

- Excel is read by excelize, in Go, so an S3 client in Go is needed whatever reads CSV and Parquet. `httpfs` would be a second S3 client, with credentials and certificate settings of its own.
- Its one gain is reading part of a Parquet file. One column of three took 192,512 bytes of an 8,779,007-byte file. A CSV is fetched whole either way, and scoot reads every row.
- It is 26 MB on linux-amd64, one more file a platform, matched to the DuckDB version at every upgrade.

Reading the bytes as they arrive, with no copy, was turned down too. Parquet and `.xlsx` files keep their index at the end, so only a CSV could be read that way.

**What reopens this:** a real feed of large Parquet files of which a pipeline needs a small part, a few columns or the rows past a watermark.

## Consequences

- **The whole file set is fetched before any of it is read.** One DuckDB statement can then read all of it, a lost connection fails before a row is read, and the files' columns can be compared first. The alternative, to fetch, read and delete one file at a time, needs disk for the largest file only, but takes a statement a file and lets the first file fix the columns of the rest. The cost is disk for the whole set beside the extract, and a first load of years of files is where it would show. No such feed was named when this was decided.
- **Fetched copies are kept in a folder of the run's own under `SCOOT_TEMP_DIR`,** where DuckDB already spills, readable by scoot's account alone. DuckDB left other files there alone when it closed (one probe on Linux, DuckDB v2.0.1). There is no setting for how much disk a run may use. Before it fetches, scoot adds up the listed sizes and fails if they exceed the free space, giving both numbers. Another process can still fill the disk, which fails the fetch.
- **Each pipeline run fetches its own copies.** Five pipelines that read five sheets of one workbook fetch it five times, and may see different versions of it. Sharing copies within a run can come later without a change to any project file.
- **Fetched copies are deleted as soon as the extract table is filled,** and when the pipeline run fails or is cancelled. No option keeps them. A killed process deletes nothing, so each folder holds a lock the system releases when its process ends, and the next run that fetches removes the folders nobody holds. How the lock behaves on Windows and on a network file system is not tested.
- **Scoot takes the SHA-256 of every data file a run reads,** a `local` one included. A fetched file is hashed as it arrives, at no cost that could be told from the noise: copying 1 GB to disk ran at 193 to 231 MB/s without the hash and 183 to 212 MB/s with it. A `local` file needs one more full read, at about 1 GB/s when it is cached and at the network's speed on a share. A hash cannot choose what to fetch, since SFTP and FTP give none, and does not show that a file is finished. What it decides is left to the ticket on what identifies a file (#344).
- **A data file that changes while it is read fails the pipeline run,** naming the file, before the target is touched, and is not retried. For a remote file the bytes received must match the listed size, and size and modified time must be the same after the fetch; on S3 the fetch asks for the ETag that was listed. Fewer bytes than were listed may also mean that the transfer was cut short and the server called it whole (#456), so the message names both, and running again cures both. For a `local` file, size and modified time are compared from before the hash to after the read. An upload that stands still throughout is not caught.
- **A lost connection is retried as for SSAS:** up to three attempts a file, each on a new connection and from the first byte, because resuming could join two versions of a file. A minute with no bytes counts as a lost connection. A login the source refuses is tried once in a run. Neither number is a setting.
- **Cancel is the context alone (ADR 0012).** The SFTP and FTP libraries take no context for a fetch, so scoot closes the connection under them.
- **`plan` may fetch.** It needs the columns, so it fetches the files whose columns it needs and deletes them as a run does. Its line "no source rows were read" needs other words for a file source. How many files that takes is left to the ticket on CSV and Parquet (#346).
- Nothing here has been run against an SFTP, FTP or S3 server.

## Amendment: what reads the copy, and what has been run

*Added 28 December 2026. The decision stands: Go fetches each remote data file whole, and the copy is what is read. These are facts of the build that the text above has otherwise, or had as not known.*

- **DuckDB's built-in reader reads the copy of a Parquet file alone.** Scoot's own code reads a CSV file (ADR 0025 as amended) and a workbook (ADR 0027); excelize is not used. That a CSV file could now be read as its bytes arrive changes nothing here: the whole file set is still fetched first, for the reasons given.
- **The fetch runs against an SFTP server, FTP servers and an S3-compatible store in every full run of the tests,** each in a container. It has not been run against S3 itself, nor against an IIS or appliance FTP server.
- **The folder's lock is tested on Windows too,** a killed process included. It is not tested on a network file system.
- **On Windows the folder is not kept from other accounts.** Scoot asks for a folder of its own account's, which Linux gives and Windows does not: there it has the permissions of the folder it is in. So where `SCOOT_TEMP_DIR` names a folder other accounts can read, they can read the copies while a run holds them.

## Amendment: the FTP driver asks a file's size before it fetches it

*Added 1 January 2027, decided with the owner (#456).*

An FTP server says that a transfer is complete once the last byte has left it. What is then in the buffers of a proxy or a firewall can still be lost, and the driver had no error to give: the run failed the file as one that changed, which is not tried again, though nothing had changed and a second run cured it.

- **The FTP driver asks `SIZE` before `RETR` and takes fewer bytes than that for a lost connection,** which the run tries again as any other: three attempts, each on a new connection and from the first byte.
- **The costs are accepted.** It is one more command a file. A file that really shrank is fetched up to three times before it fails as changed, where the text above says that a changed file is not retried.
- **A server without `SIZE` stays as it was:** the bytes are counted against the listed size alone, and fewer fail the pipeline run with the message that names both causes.
