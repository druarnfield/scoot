# Scoot checks the extract against the target definition before writing

Targets get sized columns: a string column takes the source's declared length exactly, and a column may be declared `NOT NULL`. Reading the `mssql` extension at v0.3.0 showed that its bulk path cuts an over-length string or binary to the column's bound with no error, and that an insert of 1,000 rows or fewer takes a different path where the server decides. What the bulk path does with a NULL in a `NOT NULL` column could not be determined. So scoot checks the staged extract itself, in DuckDB, before anything is sent: the longest value of every bounded column against its bound, every non-nullable column for NULLs, and every conversion to a declared type. A violation fails the pipeline run with the target untouched.

The alternatives were to give every string `nvarchar(max)`, which cannot be an index key and slows joins and grouping, or to trust the extension and the server, which loses data silently.

## Consequences

- Every pipeline run pays for one aggregate pass over the staged extract.
- A source value longer than its declared length (possible when an Oracle column is sized in bytes, or through a query expression) stops the load instead of being cut.
- The check is scoot's own and must be kept even if a later extension version starts rejecting over-length values.
- A column override may declare `char` or `varchar` for a column whose extract is Unicode. SQL Server replaces a character the column's code page cannot hold with a lookalike or `?` and reports nothing, so the check also fails on any such character.
