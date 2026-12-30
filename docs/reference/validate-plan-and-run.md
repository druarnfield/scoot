# Previewing and checking

For the person who writes a project's files or runs scoot: what `validate`, `plan` and `run` each read, and what a plan shows.

- `scoot validate`: files only.
- Run `scoot validate` as you go: it needs no connection, reports every problem in a file at once with its line, and lists the variables the project refers to.
- `scoot plan`: connects to the environment and each selected source, reads metadata only (no source row), and never writes.
- For an SSAS source the metadata is the schema block at the head of the statement's response, so `plan` sends the pipeline's statement, reads that block and closes the connection; it waits as long as the server takes to start answering.
- A clean plan of an SSAS pipeline does not prove the account may read the rows: a permission error can arrive after the schema block and is met only by a run, and the header of such a plan says so.
- When chunk values come from a values statement, `plan` runs that statement to its end to get the first chunk value: its rows are the only source rows `plan` reads. The header of such a plan names the pipelines whose values statement it ran and says that no other source row was read, and the JSON document has `values_statement_ran` on each pipeline.
- It shows each pipeline's action, definition changes, warnings, and any block with what to do.
- A column added in place, or a clustered index changed in place, under append or group replace is made by a run that extracts rows: an empty extract leaves the target as it is and the change waits.
- A pipeline is blocked in `plan` for the same reasons it would fail in `run`.
- For a pipeline that reads data files `plan` lists the files and opens none, but for a loaded file it must hash and, under some group replaces, [look into for a first row](loaded-files.md#groups-of-files): it counts the files a run would read, and for a pipeline it shows in full it shows which, and it blocks when none matches (`no_matching_file`), and it cannot show a header that lacks a column or a value that does not fit: [`scoot preview`](previewing-a-data-file.md#preview-a-csv-file) does, for one file.
- Of [Parquet files](parquet-files.md) it reads the footers, unless every column is listed with a type.
- `scoot run` validates first and uses the same decision function as `plan`, so what `plan` showed is what `run` decides.
