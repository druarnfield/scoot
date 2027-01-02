# The types of an SSAS source

For the person who writes a project's files: what each type an SSAS server declares lands as, and what an override reads from a measure with no declared type.

| Server type | Target |
|---|---|
| `xsd:long` and narrower integers | `bigint` |
| `xsd:double` | `float` |
| `xsd:float`, a 4-byte real | `float`, holding the real itself, widened to a double |
| `xsd:decimal` | `decimal(19,4)`; a value with more than four decimal places fails the read, never rounded |
| `xsd:string` | `nvarchar(4000)`, with `unknown_string_length` |
| `xsd:dateTime` | `datetime2(6)` |
| `xsd:boolean` | `bit` |
| anything else | refused (`refused_type`) |

Three values of the two floating types land as follows, in a declared column and in a numeric cell of an undeclared one:

| Value | What lands |
|---|---|
| A 4-byte real (`xsd:float`) | The real itself, widened to a double. The server prints a real in nine digits, and those digits read as a double are another value: the real printed as `1.00000001E-1` lands as `0.10000000149011612`, where the same text in an `xsd:double` column lands as `0.100000001` |
| A NaN | Nothing. It is read as a NaN, one NaN whatever the server held, and the check before writing fails the pipeline run with `check_failed`, naming the column |
| Negative zero | `0`. The sign of a zero is not kept |

**A 4-byte real lands another value than it did in releases up to 0.3.2,** which landed the double its nine printed digits name. Both agree to the nine digits and differ after them, so a comparison for equality against a value landed before can fail. A row landed before keeps its value until it is loaded again. Negative zero landed as `-0` in those releases.

A number in an `xsd:float` column that no 4-byte real holds fails the read with `extract_failed`, naming the column and the row.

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
