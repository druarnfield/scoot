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

Three values of the two floating types land as follows where the column lands as `float`, a declared column and a numeric cell of an undeclared one alike:

| Value | What lands |
|---|---|
| A 4-byte real (`xsd:float`) | The real itself, widened to a double. The server prints a real in nine digits, and those digits read as a double are another value: the real printed as `1.00000001E-1` lands as `0.10000000149011612`, where the same text in an `xsd:double` column lands as `0.100000001` |
| A NaN | Nothing. It is read as a NaN, one NaN whatever the server held, and the check before writing fails the pipeline run with `check_failed`, naming the column |
| Negative zero | `0`. The sign of a zero is not kept |

Under an override to a text type they land otherwise:

- **In a declared column** a 4-byte real lands as the text of the widened value, up to 17 digits where the server prints nine, with a sign, a point and an exponent beside them: give the column room, because a text too long for it fails the pipeline run with `check_failed`. A NaN lands as the text `nan`.
- **In an undeclared column** each cell lands as the server printed it, so `-0`, `NaN` and a real's nine digits stay as they are.

**A 4-byte real can land another value than it did in releases up to 0.3,** which landed the double its nine printed digits name. Where nine digits do not name the real exactly, the two values differ after them, so a comparison for equality against a value landed before can fail, and the text of a declared real is longer. A real such as `1.5`, which nine digits name exactly, is unchanged. A row landed before keeps its value until it is loaded again.

**A `merge` whose `key`, or a `group_replace` whose `group_by`, holds a column declared `xsd:float` needs one run with `--full-refresh`** after the upgrade from such a release: [Full refresh](strategies.md#full-refresh). Without it the rows landed before are not found by their old values and stay beside the new ones, with no error. The same holds for a measure that lands as `float` from cells of `xsd:float`.

A number past the range of a 4-byte real, in an `xsd:float` column or cell, fails the read with `extract_failed`, naming the column and the row, under an override to a text type too. One too small for a 4-byte real is read as `0`.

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
