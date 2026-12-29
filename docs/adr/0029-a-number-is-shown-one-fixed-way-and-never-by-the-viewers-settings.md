# A number is shown one fixed way, and never by the viewer's settings

A text column loads the number as shown from a cell that holds a number (ADR 0026), and scoot renders it itself (ADR 0027). Excel has no single answer for what a cell shows: the same file shows `12/27/2026` on one machine and `27/12/2026` on another, and a wide column shows digits that a narrow one rounds. A pipeline run must load the same text wherever it runs, so scoot picks one reading of every number format and fails where the file itself leaves the reading to the machine.

**A format is rendered as its code is written,** with `.` and `,` as the code has them and month names in English, whatever the machine that saved or opens the file would show.

**A format that says "the system's date" and no more fails in a text column, and names the cell.** These are the built-in formats 14 and 22 and the tags `[$-F800]` and `[$-F400]`. About 56,000 cells of the real test workbooks use format 14.

- `short_date:`, on the column or in the `excel:` block and written in the letters of T-SQL's `FORMAT()` as `formats:` is, says how format 14 is shown. Format 22 is shown as that date, a space and `H:mm`.
- `[$-F800]` and `[$-F400]` stay refused, with or without the key.
- The message says that a `date` column takes the cell whatever its format.

**General shows the stored value in plain digits,** at 15 significant digits, whatever the column's width. An exponent appears only where plain digits cannot write the value. This departs from the screen on purpose: Excel shows a 13-digit product code as `9.31235E+12` in a cell, and scoot loads its digits.

Turned down:

- **The standard's table for format 14, `mm-dd-yy`.** No Excel shows it, and the text would be wrong for every author.
- **Showing format 14 as an American Excel does.** Half the files would load a day and month the wrong way round with nothing said.
- **ISO text for format 14.** It is unambiguous, but it is not what the author sees on the sheet, and a text column is declared to hold what is seen.
- **General as a cell of default width shows it.** `18474075.5625` would load as `18474075.56`, and the width of a column is not the value.

## Consequences

- **Padding and fill show nothing.** A format's `_` and `*` add no character, and the number as shown is trimmed, so an accounting format's ` $1 ` lands `$1`.
- **A format that hides the value lands empty text.** `0;;;@` on a zero shows nothing, and a text column loads empty text: not NULL, since nothing is NULL but a null word or a cell that is not there, and not a failure.
- **A negative that rounds to zero shows its sign,** `-0.00`, as Excel does.
- **Serial 60 in the 1900 system shows `29/02/1900`** under a date format, as Excel does. In a date column it fails (ADR 0026).
- **What the renderer cannot do exactly fails, naming the cell and the format:** a fraction, a `[DBNum]` format, an era year, a month name under a tag that is not English, and a built-in format with no code in every language (ids 5 to 8, 27 to 36 and 50 to 58). *Added 28 December 2026, decided with the owner:* and the built-in formats 42 and 44, the accounting formats with a currency, because Excel shows them with the currency of whoever opens the workbook. The prototype refused 72 of 1.63 million real number cells.
- **Only a number is shown through its format.** A text cell lands its stored text, and a null word is never matched against a number as shown (ADR 0026).
- **Nothing here was checked in Excel.** What Excel shows for a format is read from the standard and from Excel's outputs as other projects recorded them. The build compares the renderer with Excel itself where a case is in doubt.
