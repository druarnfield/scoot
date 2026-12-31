# The checks before a first run

For the operator: what `scoot doctor` checks, what it does for each source kind, and what scoot creates itself.

`scoot doctor` is read-only and runs every check it can, even after one fails: the engine and DuckDB versions, the CA bundle, the temp directory, the memory limit, the variables the project refers to, the environment's connection, the state schema, each database, the right to create schemas, and every source. A warning (an orphan load table or key table, a target whose pipeline is gone) never changes its exit code. When `doctor` cannot list a database's load tables it says so in a warning of its own (`load_tables_unread`): no orphan load table is reported for that database then, and there may be one. In the same way, when it cannot read the managed targets from `_scoot` it says so (`targets_unread`): no `target_without_pipeline` is reported then, and there may be a target without a pipeline.

**Every check sees only what its login may see.** SQL Server shows a login the objects it has some right on, and gives no error for the others. So `state_schema` passes where it finds no state schema, and says that it is missing or is not visible to this login: `doctor` cannot tell which. No `target_without_pipeline` and no `targets_unread` is given then. A load table or key table the login may not see is left out with no warning. A result with no failure and no warning therefore means that nothing is wrong among what this login may see, and not that nothing else is there.

`plan` needs read-only credentials for the environment, including the `_scoot` schema, and for each source.

Every driver is compiled into scoot, so `doctor` always tries the environment and every source whose variables are set.

Under [Windows authentication](project-file.md#how-scoot-logs-in), `environment_connects` and `source_connects` say `Windows authentication as` and the account, which is the server's own name for the login it took. A failed login names the account Windows reports for the process. Where a variable gives the authentication and does not hold `password`, `env_var_set` leaves out the variables of that connection's `user` and `password`, which are not read.

For an SSAS source, `doctor` looks the instance up when the source names one, logs in and runs one fixed statement, `EVALUATE ROW("ok", 1)`. It never sends a pipeline's own statement. Its message says which step failed: the SQL Server Browser, the instance, the login or the database. A run that fails at the same step says the same.

For a `local` file source, `doctor` checks that the root exists, is a folder and can be listed, and opens no data file. For an `sftp` source it connects, logs in and lists the root, and fetches nothing ([File sources](operating-file-sources.md)). For an `ftp` source it does the same, and says whether the server offers `MLSD`. For an `s3` source it lists the root with the source's keys, and fetches nothing.

Scoot never creates a database: create each one a project writes to first. It creates the `_scoot` schema, and any schema a target needs when `create_schemas` is true.
