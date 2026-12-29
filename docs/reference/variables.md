# The variables scoot reads

For the operator: the environment variables that scoot itself reads, and what its working data needs.

| Variable | Described |
|---|---|
| `SCOOT_TEMP_DIR`, `SCOOT_MEMORY_LIMIT` | [Working data](#working-data) |
| `SSL_CERT_FILE`, `SSL_CERT_DIR` | [Supplying a CA bundle](../how-to/connect-to-a-sql-server-whose-certificate-is-refused.md#supplying-a-ca-bundle) |
| `SCOOT_XMLA_TRACE` | [Operating an SSAS source](operating-an-ssas-source.md) |
| `SCOOT_LOG_FORMAT` | [What you may rely on](what-you-may-rely-on.md) |
| `SCOOT_ENVIRONMENT`, `NO_COLOR` | [The environment and the colour of the log](#the-environment-and-the-colour-of-the-log) |

## Working data

DuckDB runs in memory with no database file; it spills to disk under pressure. What it spills is the rows of the pipeline being run, unencrypted, so `SCOOT_TEMP_DIR` wants the care the data does. The one exception is a pipeline that declares [`excel.password`](workbooks.md#an-encrypted-workbook): it runs on a DuckDB of its own that spills nothing, says so in an INFO line, and fails for want of memory where another pipeline would have spilled. A copy of its workbook fetched from a remote source is still put there, encrypted as the source has it.

| Variable | Default | Sets |
|---|---|---|
| `SCOOT_TEMP_DIR` | `/tmp/scoot`; on Windows `scoot` under the user's temp directory | Where DuckDB spills, and where the fetched copies of the data files of an `sftp`, `ftp` or `s3` source go. Give a large, writable mount for large extracts. `doctor`'s `temp_dir` check reports its free space |
| `SCOOT_MEMORY_LIMIT` | 80% of the machine's memory, or of the memory limit of the container or cgroup scoot runs in; on Windows about 78% | DuckDB's memory limit, written as DuckDB writes one (for example `8GB`). `doctor`'s `memory_limit` check reports the one in effect |

So a binary on a shared server takes up to 80% of the whole machine's memory before it spills, whatever else runs there: set `SCOOT_MEMORY_LIMIT` on such a server. On Linux a hard limit on scoot's own cgroup counts (`docker run --memory`, or `MemoryMax=` on the systemd service that runs it); a limit set only on a parent, such as a slice, does not, and neither does `MemoryHigh=`. On Windows it comes to about 78% of the installed memory (12.5 GiB of 16), and whether a job object's limit counts was not tested.

## The environment and the colour of the log

| Variable | Default | Sets |
|---|---|---|
| `SCOOT_ENVIRONMENT` | Not set: the project's `default_environment` | The environment that `plan`, `run`, `status`, `files` and `doctor` connect to where `--environment` is not given. The flag wins over it. A name the project lacks ends the command with `unknown_environment` and exit 2, and a variable set to nothing counts as not set |
| `NO_COLOR` | Not set | Set, to any value or to nothing, it takes the colour off the level of each text log line. Scoot colours only that word, only where stderr is a terminal, and never a JSON log line or a result on stdout |
