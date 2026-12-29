# CSV files

For the person who writes a project's files: how a CSV file is split into records and fields, what a column of each type takes, and which files fail. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

| Key | Described |
|---|---|
| `csv`, `delimiter`, `quote`, `escape`, `header_rows`, `skip_rows`, `encoding` | [The csv block](#the-csv-block) |
| `header`, `column`, `optional` | [Finding a column in a CSV file](#finding-a-column-in-a-csv-file) |
| `decimal_mark`, `thousands_mark`, `negative`, `symbols`, `percent`, `duration`, `formats`, `yes`, `no`, `null_words` | [How a column's values are written](column-values.md) |

## How a CSV file is read

Nothing is guessed from the file. How it is split into records and fields is what [the csv block](#the-csv-block) says, or that block's defaults; every field is then read as text, and scoot converts each to its column's type by the rules below. This is what a column takes with nothing more declared; anything else needs a key ([How a column's values are written](column-values.md)).

| A column of type | Takes |
|---|---|
| `char`, `varchar`, `nchar`, `nvarchar` | The text as written, spaces kept. One longer than the type fails |
| `tinyint`, `smallint`, `int`, `bigint`, `decimal`, `numeric`, `money`, `smallmoney`, `float`, `real` | Digits, a `-` or `+` before them, one `.` as the decimal mark, and an exponent: `-1204.5`, `.5`, `1.5E-7`. A space may follow the sign. Nothing else without a key: no thousands mark, no currency sign, no brackets, no `%` |
| `date`, `datetime2(n)`, `datetime`, `smalldatetime`, `time(n)` | ISO text: `2026-12-27`, `2026-12-27 14:05:00`, with a `T` in place of the space if you like, and `14:05`. A closing `Z` is allowed and changes nothing. A time zone offset is refused |
| `bit` | `true`, `false`, `yes`, `no`, `y`, `n`, `1` or `0`, in any case |
| `uniqueidentifier` | Text in the form `8-4-4-4-12`, in either case and without braces: `0f8fad5b-d9cb-469f-a165-70867728950e` |

- **An empty value with no quotes is NULL.** A quoted empty value, or one of spaces only, is empty text in a text column and NULL in any other.
- **A number, a date and a yes or no ignore the spaces around them.** Text does not.
- **A decimal with more places than its column rounds half away from zero.** A whole-number column takes only a whole value: `1.0` and `1E3` fit, `1.6` does not.
- A value out of the type's range fails.
- **A `date` column drops a time,** a `time` column refuses a date, and a fraction of a second is read to seven digits and kept to six.
- **A value that does not fit fails the pipeline run,** and the target is left untouched ([The report of values that do not fit](column-values.md#the-report-of-values-that-do-not-fit)).

## The csv block

```yaml
# part of a pipeline file
source: sales_share
files: exports/orders-*.csv.gz
format: csv
csv:
  delimiter: ";"
  skip_rows: 2
  encoding: latin-1
target: staging.orders
strategy: full
columns:
  order_no: nvarchar(20)
  net: {type: "decimal(18,2)", header: ["Net*", "Total ?"]}
  memo: {type: nvarchar(200), column: 7}
  discount: {type: int, optional: true}
```

These keys say how a file is split into records and fields. Each has a fixed default, so one left out is not a guess. The block also takes the keys of how values are written that hold for every column, and `null_words` ([How a column's values are written](column-values.md)).

| Key | Default | Rule |
|---|---|---|
| `delimiter` | `,` | One character, or the word `tab` |
| `quote` | `"` | One ASCII character, or the word `none` where a quote is a character like any other |
| `escape` | the quote, doubled | What stands before a quote that is part of a quoted value: one ASCII character, such as `"\\"` |
| `header_rows` | `1` | `1`, or `0` for a file with no header. A header is never several rows |
| `skip_rows` | `0` | How many lines stand above the header. A blank one counts, and a quote in one means nothing |
| `encoding` | `utf-8` | `utf-8`, `utf-16`, `latin-1` or `windows-1252`, which is what Excel on Windows saves a CSV file in. Any other is refused |

There is no key for comments, for the longest line or for trimming. A file whose name ends in `.gz` or `.zst`, in any case, is decompressed as it is read.

### Finding a column in a CSV file

| Key of an entry | Rule |
|---|---|
| `header` | What the column's header reads, where that is not its name: a text, a pattern, or a list of either. `*` is any run of characters, `?` is one, and `~` before `*`, `?` or `~` makes it that character. Case, spaces, line breaks, `-` and `/` count for as little as they do in a name |
| `column` | The column's place in the file, from 1. Beside a header, both must hold |
| `optional` | `true`: a file may lack the column, which is then NULL |

- **`column` says which of two columns of one name is meant,** and reads a column that has no header. Where the column at that place has another header, the pipeline run fails.
- **With `header_rows: 0` every entry of a column of the data needs `column`,** and none may give `header`.
- **`optional` covers a column that is not there,** not one that has moved: a header found at another place than `column` says fails all the same.

### Files that are odd, and files that fail

These are read:

- a byte-order mark, which is dropped;
- lines that end in LF or in CRLF, and any line break, delimiter or doubled quote inside quotes;
- blank lines, which are passed over and not counted as records. In a file of one column a line with no value is a blank line; write `""` for an empty text;
- empty fields past the last header, which are passed over;
- spaces around a quoted value, however many, which are not part of it. Spaces in a value with no quotes are;
- a header and no rows, which is a good file of no rows. So is a file of no bytes under `header_rows: 0`.

These fail the pipeline run with the target untouched. The error names the data file and, where the fault is in one, the record, counted from 1 below the header:

- a record with more or fewer fields than the header, or than the first record where there is no header;
- a quote that is never closed, and text after a closing quote;
- a byte that is not in the declared encoding, also in a column you do not load. Latin-1 has nothing at `0x80` to `0x9f`, so under `encoding: latin-1` a file in Windows-1252 fails at its first euro sign or curly quote, and the message names `encoding: windows-1252`, which reads those bytes. Windows-1252 itself gives no character to five bytes, `0x81`, `0x8d`, `0x8f`, `0x90` and `0x9d`, and a file that holds one fails;
- a file that mixes LF and CRLF outside quotes;
- a UTF-16 file with the high byte of each character first (big-endian) and no byte-order mark. With the mark it is read;
- a file of no bytes that should have a header, and one with fewer lines than `skip_rows`;
- a compressed file that is damaged or cut short;
- a record of more than 2,000,000 bytes, its line break counted. A quote that is never closed makes the rest of the file one record, and fails so in a large file.

No key drops, pads or sets aside such a record. A CSV file with no compression that was cut short at the end of a line cannot be told from a whole one.
