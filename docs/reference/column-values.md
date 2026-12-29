# How a column's values are written

For the person who writes a project's files: the keys that say how a number, a date or a yes or no is written in a CSV file or a workbook, and the report of the values that do not fit. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

| Key | On a column of | Meaning |
|---|---|---|
| `decimal_mark` | a number | The one character before the fraction, in place of `.` |
| `thousands_mark` | a number | The one character between groups of three digits. It is taken only between groups of three, and grouped digits do not start with a `0`: `1,20` and `0,123` fail. `" "` is also the no-break and the narrow no-break space |
| `negative` | a number | A list of `brackets`, for `(9.00)`, and `trailing_minus`, for `9.00-`. A leading `-` is always taken |
| `symbols` | a number | A list of texts, such as `"£"` or `USD`, one of which is removed from either end, inside or outside the sign or the brackets: `-£5.00`, `£-5.00`, `(£5.00)` and `5.00 USD`. One that is not listed is never removed |
| `percent: true` | a number | `15%` is 0.15, and `0.15` is still 0.15 |
| `duration` | a number | `hours`, `minutes`, `seconds` or `days`. The text is read as `h:mm` or `h:mm:ss`, with a leading `-` and a fraction of a second allowed, and lands in that unit: `36:30` is 36.5 hours. A whole-number column takes only a whole number of the unit. Such a column takes no plain number and none of the keys above |
| `formats` | a date or a time | A list of the ways the value is written besides ISO text, in the letters of T-SQL's `FORMAT()` (below) |
| `yes`, `no` | `bit` | The words for each, in any case. Given together, they replace the whole set, `1` and `0` included, and share no word |
| `null_words` | the `csv` or `excel` block only | Texts that are NULL in every column, matched before anything else, with the spaces around them ignored and in any case. Not empty text, which is NULL already |

A file that writes `1.204,50`, `(9.00)`, `03/04/2026` or `J` says so in the pipeline, on the column or once for every column in the `csv` block. Scoot never takes such a value unasked: `1,200` is 1.2 in half of Europe.

```yaml
# part of a pipeline file
csv:
  decimal_mark: ","
  thousands_mark: "."
  formats: [d/M/yyyy, "d/M/yyyy H:mm"]
  null_words: ["-", n/a]
columns:
  order_no: nvarchar(20)
  net: {type: "decimal(18,2)", negative: [brackets], symbols: ["£"]}
  discount: {type: "decimal(9,4)", percent: true}
  ordered_on: date
  paid: {type: bit, yes: [J, ja], no: [N, nein]}
  worked: {type: "decimal(9,2)", duration: hours}
```

- **`decimal_mark`, `thousands_mark`, `negative`, `symbols` and `formats` may be given in the `csv` block, or in the `excel` block of a pipeline that reads workbooks,** for every column whose type takes them.
- A column's own key replaces the block's and does not add to it: `symbols: []` on a column takes none.
- A format with no date is passed over by a date column, and one with a date by a `time` column.
- **In a number a space may stand between any two of its pieces** (sign, bracket, symbol, percent sign, digits) and never inside the digits: `£ 124.00`, `15 %` and `( 5.00 )` fit where their keys are declared.
- **The letters of a format** are `d dd ddd dddd M MM MMM MMMM yy yyyy H HH h hh m mm s ss tt` and `f` to `fffffff`. `d`, `M`, `H`, `h`, `m` and `s` take one digit or two, and the doubled letters exactly two. `yy` is 20xx from 00 to 49 and 19xx from 50 to 99. `MMM`, `MMMM`, `ddd`, `dddd` and `tt` are English and ignore case; `MMM` is the three letters only, so `Sept` fails, and a weekday's name must agree with the date. `h` goes with `tt`, and `H` is the hour of 24. Any other text stands for itself, and letters go in quotes or after a backslash: `yyyy-MM-dd'T'HH:mm`.
- **A value that fits two formats with different results fails.** The order of the list never decides: under `[d/M/yyyy, M/d/yyyy]`, `27/12/2026` loads and `03/04/2026` fails.
- ISO text is always taken beside the formats, and counts as one of them.
- **`validate` refuses** a key on a column whose type cannot take it; a mark of more or less than one character; a `thousands_mark` equal to the decimal mark; `symbols: ["%"]`, for which there is `percent: true`; `yes` without `no`, or a word in both; an empty null word; and a format with a letter that is not known, with a time zone offset (`z`, `K`), with two runs of digits and nothing between them where the first may be one digit or two (`Hmm`, `dMyyyy`), or with part of a date and not its day, month and year (`MMM yyyy`): scoot invents no day.

## The report of values that do not fit

A pipeline run converts every column of every file of the file set before it fails, so one run tells you all of it. For each column it gives how many values did not fit and the first five in the order of the files, each by its data file, its record, the value and the reason. Records are counted from 1 below each file's header, or from the file's first record under `header_rows: 0`.

```
3 values of the 2 data files read do not fit the types their columns declare. net: 2 values do not fit decimal(18,2). sales-11.csv, record 42: "1,204.50" is not a number written as digits, with a sign before them, one point and an exponent at most; declare thousands_mark: ",". sales-12.csv, record 7: "(9.00)" is in brackets; declare negative: [brackets]. ordered_on: 1 value does not fit date. sales-11.csv, record 3: "03/04/2026" is not ISO text, as 2026-12-27, 2026-12-27 14:05:00 and 14:05 are; declare formats: ["d/M/yyyy"] or formats: ["M/d/yyyy"].
```

- **Where a key would have made the value fit, the message names it,** after `declare`. Scoot finds it by reading the value again with the key, so a key is named only when it works. Where two would, both are named with `or` between them, and which is right is yours to say: `03/04/2026` is a day in March or in April.
- **A value longer than its column, or outside its type's range, is reported here** with the rest, and so is a NULL in a column declared `nullable: false`: an empty value, a null word, a value of spaces, or every record of a file that lacks the column where it is `optional`. The check before writing cannot name a record, so these are found while the file is read.

A value of a workbook is named by its data file, its sheet and its cell: `branch-sales-11.xlsx, sheet "Sales Nov-26", H42: "five" is not a number`. A row without a column of `every_row_has` is named by its row number and the column only, the first five of them, since such a row is often a total.

The error holds values from the file, so do not paste it into a tracker when the file's data is not yours to share.
