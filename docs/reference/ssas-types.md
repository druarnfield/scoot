# The types of an SSAS source

For the person who writes a project's files: what each type an SSAS server declares lands as, and what an override reads from a measure with no declared type.

| Server type | Target |
|---|---|
| `xsd:long` and narrower integers | `bigint` |
| `xsd:double`, `xsd:float` | `float` |
| `xsd:decimal` | `decimal(19,4)`; a value with more than four decimal places fails the read, never rounded |
| `xsd:string` | `nvarchar(4000)`, with `unknown_string_length` |
| `xsd:dateTime` | `datetime2(6)` |
| `xsd:boolean` | `bit` |
| anything else | refused (`refused_type`) |

An MDX measure has no declared type. With no override it lands as `float` with the plan warning `undeclared_type`, naming the column; a currency measure then passes through a double, and an override to `decimal(19,4)` reads it exactly, from the printed text, never through a double. A string, date or boolean cell in an undeclared column with no override fails the read, naming the column, the row and the cell's type.

A column override (`columns:`) names the target column. On a declared column the reader still parses by the server's type and DuckDB casts to the override. A text month key keeps its leading zeros unless overridden to a number. Overridden columns are skipped when chunks' schemas are compared.

On an undeclared column the override picks what is read from each cell:

| Override | What is read |
|---|---|
| `decimal(p,s)`, `numeric`, `money`, `smallmoney`, and the integer types | A decimal or integer cell, exactly, from its printed text and never through a double |
| `float`, `real` | Any numeric cell, as a double |
| `nvarchar(n)` and any other type not listed here | Each cell as the server printed it |
| `datetime2`, `datetime`, `smalldatetime`, `date` | Date cells only |

A cell that does not fit fails the read, naming the column, the row and the cell's type.

Where an overridden declared column is converted depends on `chunks`, and so does the failure of a value that does not convert. A chunked pipeline converts it in each chunk's statement, and the pipeline run fails with `extract_failed`, naming the column. A pipeline with no `chunks` converts it in the check stage, and the pipeline run fails with `check_failed`.
