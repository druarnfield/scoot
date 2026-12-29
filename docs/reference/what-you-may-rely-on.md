# What you may rely on

For whoever calls scoot from a scheduler or a script: the exit codes, documents, log fields and codes that stay as they are, and the text forms that do not. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

**Stable contracts** (fields and values may be added; none is renamed or removed without a new engine version: a minor version before 1.0 and a major one after, with the change listed in the release notes):

- the **exit codes**: 0 did its job and found nothing bad (a `run` where every pipeline is skipped included); 1 did its job and reports a problem (a failed pipeline run, a blocked plan, a validation problem, a failed check); 2 could not do its job (a usage error or any engine error); 130 and 143 for SIGINT and SIGTERM. The highest applies;
- the **`--format json`** documents of `plan`, `status`, `files list`, `doctor` and `validate`;
- the **JSON log lines** (`--log-format json` or `SCOOT_LOG_FORMAT=json`): the field names `time`, `level`, `msg`, `run_id`, `event`, and where they apply `pipeline`, `stage`, `rows`, `duration_ms`, `file`, `bytes`, `code` (on a warning that has one), `outcome`, `counts` (on the line that ends a run: `succeeded`, `failed`, `skipped`, `interrupted`, `not_started`), `error`, and every `event` value;
- every **code set**: block, skip, warning, action, error and check codes.

A pipeline's error carries SQL Server's number in `sql_error_number` when SQL Server refused a statement, a bulk copy of the load included.

**Not stable: every text form** (the `plan` table, `status` rows, what `files` prints, `doctor` and `validate` lines, text log lines). **Do not parse them.** Read `--format json`, the JSON log or the exit code.

Output streams: stdout carries only a command's result; stderr carries the log and errors. `run` has no result document: everything it prints is a log line on stderr, ending with a closing line that names the run id and outcome. With `--format json`, exit 0 or 1 means the document is complete and exit 2 means stdout is empty.

Secrets: before any line is written, on both streams, every occurrence of the value of a variable referenced by a secret key is replaced with `***`, but only for values of 6 characters or more. The secret keys are `password`, of an environment, of a source and of a pipeline's `excel` block (the password of an encrypted workbook), and, on an `sftp` source, `private_key` and `private_key_passphrase`. On an `s3` source they are `secret_access_key` and `session_token`; `access_key_id` is not one, and is printed as a `user` is. A value of many lines is replaced as its whole text and as each of its lines of 6 characters or more. `doctor` warns (`short_password`, naming the variable) when one is shorter.
