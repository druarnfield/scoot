# What is tested

For anyone who must know what they may rely on: each statement of what scoot was and was not tested against, under the key or the subject it concerns. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## `encrypt: strict`

Of [Encrypting a SQL Server connection](sqlserver-encryption.md):

- `strict` is tested against SQL Server 2022 on Windows only: SQL Server 2017, 2019 and 2022 on Linux refuse it.

## An SSAS source

Of [An SSAS source](ssas-source.md):

- It was tested against SSAS 2022 only.

## A date at `<<chunk>>`

Of [Chunks](ssas-statements.md#chunks):

- Both date forms were tried against SSAS 2022, in both server modes, and each selected its one date.

## An MDX statement with no row

Of [An MDX statement with no row](ssas-statements.md#an-mdx-statement-with-no-row):

- Tried in both server modes.

## The number as shown

Of [The number as shown](workbooks.md#the-number-as-shown):

- **None of this has been compared with Excel itself yet:** the texts scoot is held to are Excel's as the authors of another library recorded them, and cases worked out by hand from the rules. [What is tested](../operations.md#what-is-tested-of-file-sources).

## Parquet files

Of [Parquet files](parquet-files.md):

- Not tested: a file written by Spark, and a Parquet file loaded by `scoot.exe`. Files written by DuckDB are read in the tests, on Windows too, and files written by pyarrow and pandas were loaded once, by hand. [What is tested of file sources](../operations.md#what-is-tested-of-file-sources).
