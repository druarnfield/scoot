# The checks before a first run

For the operator: what `scoot doctor` checks, what it does for each source kind, and what scoot creates itself.

`scoot doctor` is read-only and runs every check it can, even after one fails: the engine and DuckDB versions, the CA bundle, the temp directory, the memory limit, every referenced variable, the environment's connection, the state schema, each database, the right to create schemas, and every source. A warning (an orphan load table or key table, a target whose pipeline is gone) never changes its exit code. When `doctor` cannot list a database's load tables it says so in a warning of its own (`load_tables_unread`): no orphan load table is reported for that database then, and there may be one. In the same way, when it cannot read the managed targets from `_scoot` it says so (`targets_unread`): no `target_without_pipeline` is reported then, and there may be a target without a pipeline. `plan` needs read-only credentials for the environment, including the `_scoot` schema, and for each source.

Every driver is compiled into scoot, so `doctor` always tries the environment and every source whose variables are set.

For an SSAS source, `doctor` looks the instance up when the source names one, logs in and runs one fixed statement, `EVALUATE ROW("ok", 1)`. It never sends a pipeline's own statement. Its message says which step failed: the SQL Server Browser, the instance, the login or the database. A run that fails at the same step says the same.

For a `local` file source, `doctor` checks that the root exists, is a folder and can be listed, and opens no data file. For an `sftp` source it connects, logs in and lists the root, and fetches nothing ([File sources](operating-file-sources.md)). For an `ftp` source it does the same, and says whether the server offers `MLSD`. For an `s3` source it lists the root with the source's keys, and fetches nothing.

Scoot never creates a database: create each one a project writes to first. It creates the `_scoot` schema, and any schema a target needs when `create_schemas` is true.
