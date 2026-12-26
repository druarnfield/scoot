# Would another reader, or scoot's own pass over the sheet XML, read a workbook's cells faster than excelize?

Research for issue #349, on map #333. Written 27 December 2026. It builds on the excelize research (#335, `docs/research/excelize-limits.md` on branch `research/excelize-limits`) and does not repeat it.

Every claim says how it is known:

- **Run**: measured or observed by the throwaway program in `spikes/xlsx-reader-speed/` on this branch.
- **Read**: taken from a library's source, README or GitHub, and not run.

Versions: excelize **v2.11.1**, `thedatashed/xlsxreader` **v1.2.8** (the latest tag, May 2024), `tealeg/xlsx/v3` **v3.3.13**, Go 1.27.5 on linux/amd64. The machine is an AMD EPYC virtual machine with **16 cores** and 62 GB of memory. **Other agents were using it throughout: the load average was 14 to 18 on 16 cores**, so every time below is indicative, and the two runs of one case differ by up to half. Each reader is essentially single-threaded (110 to 130 per cent CPU; tealeg up to 155).

## The answer in short

- **Yes, a pass of scoot's own is much faster.** At 300,000 rows by 30 columns, against excelize's row iterator at about 67 s, a reader on `archive/zip` and `encoding/xml` took about 26 s, and the same reader with a hand-written tokenizer took about 8 s, roughly 1 million cells a second. It used less memory (93 to 98 MB against 125 MB) and **no temp disk** (excelize: 384 MB). **Run.**
- **`thedatashed/xlsxreader` is not worth taking.** It was only 1.2 times faster than excelize at 300,000 rows and slower on the narrow sheet. It turns date-formatted cells into text with no way to get the stored serial, drops the seconds' fraction by truncating (so it differs from excelize by one second on about half the date-times), ignores the 1904 date system (every date in a 1904 workbook comes out four years early), and ends quietly when a sheet is cut short between rows. Its last commit is June 2024. **Run** (speed, dates, the cut sheet), **read** (the 1904 code, the last commit).
- **`tealeg/xlsx` is out.** It loads a sheet whole (6 GB for 300,000 rows), was the slowest at every size, panics on a sheet it cannot parse, and its repository is archived. **Run** (memory, time, panic), **read** (archived).
- **All the readers return the same cell values**, apart from xlsxreader's dates. Checked cell by cell at every size. **Run.** (The 300,000-row check left tealeg out.)
- **A hybrid holds only in part.** excelize for the workbook (sheet names, visibility, defined names, the date system) costs its open: about 4 s and 360 MB of temp disk at 300,000 rows, since it unzips the sheet even when no cell is read. Merged cells, Excel tables, hidden columns and cell types all load the sheet whole in excelize (the 4.7 GB of #335), so a hybrid that wants them cheaply must read them in its own pass too. See [A hybrid](#a-hybrid). **Run** (the open's cost), **read** (which calls load the sheet).

## Test files

Made by the generator of the excelize research (`rawxlsx.go`, copied unchanged), in the layout Excel saves: shared strings, dates as serials with date formats. **Run.**

| File | Shape | Size |
|---|---|---|
| `r1000` | 1,000 data rows plus a header, 30 columns (an id, a date, a date-time, an amount, 3 columns of text new on every row, 7 of repeating text, 15 of numbers) | 0.3 MB |
| `r10000` | the same, 10,000 rows | 2.6 MB |
| `r100000` | the same, 100,000 rows | 26.6 MB |
| `r300000` | the same, 300,000 rows; byte-for-byte the `big300k.xlsx` of #335 | 80.1 MB |
| `narrow1m` | 1,000,000 rows by 5 columns (an id, a date, a date-time, an amount, one text new on every row) | 53.6 MB |

No workbook saved by Excel itself was read.

## The readers

| Name | What it is |
|---|---|
| excelize | `File.Rows`, `Next`, `Columns`, with `RawCellValue: true` (stored values), as in #335 |
| xlsxreader | `ReadRows`, a channel of rows; it holds the shared strings in memory |
| tealeg | `OpenFile` with `ValueOnly`, then `ForEachRow` and `ForEachCell` |
| own-xml | `own.go`: `archive/zip` and `encoding/xml` (`RawToken`), streaming the sheet XML, the shared strings held in memory as a `[]string` |
| own-tok | `tok.go`: the same with a hand-written tokenizer for the sheet and the shared strings |

The two of scoot's own are rough measurement aids, a few hundred lines, not product code. own-tok knows only the XML that spreadsheet writers emit: no CDATA, no DOCTYPE, and no well-formedness check beyond what it needs.

Every reader's work per cell is the same: count it and its length. Time is from open to the last cell, inside the process. Peak memory is the process's `VmHWM`. Temp disk is the peak size of a fresh temporary directory, sampled every 50 ms; `Close` left nothing behind in any run.

## Results

Two runs of every case, shown as the range. **Run.** The timed runs used the readers of scoot's own before the check for `</sheetData>` (below) was added; it is one comparison per tag and was not timed again.

| Size | Reader | Wall time | Peak memory | Temp disk |
|---|---|---|---|---|
| 1,000 × 30 | excelize | 0.59 – 0.60 s | 18 – 22 MB | 0 |
| | xlsxreader | 0.49 – 0.72 s | 14 – 15 MB | 0 |
| | own-xml | 0.13 – 0.16 s | 14 – 15 MB | 0 |
| | own-tok | 0.03 s | 11 MB | 0 |
| | tealeg | 0.92 – 2.09 s | 31 MB | 0 |
| 10,000 × 30 | excelize | 2.3 – 4.4 s | 57 MB | 0 |
| | xlsxreader | 4.4 – 4.6 s | 20 – 22 MB | 0 |
| | own-xml | 1.35 – 1.6 s | 18 – 22 MB | 0 |
| | own-tok | 0.35 – 0.66 s | 15 MB | 0 |
| | tealeg | 4.9 – 10.5 s | 207 – 209 MB | 0 |
| 100,000 × 30 | excelize | 25.7 – 32.4 s | 43 – 47 MB | 125 MB |
| | xlsxreader | 19.6 – 31.8 s | 54 – 58 MB | 0 |
| | own-xml | 9.6 – 9.7 s | 42 – 48 MB | 0 |
| | own-tok | 2.7 s | 38 MB | 0 |
| | tealeg | 50.7 – 62.7 s | 2,054 – 2,084 MB | 0 |
| 300,000 × 30 | excelize | 67.1 – 67.7 s | 124 – 125 MB | 384 MB |
| | xlsxreader | 56.3 – 57.3 s | 140 – 147 MB | 0 |
| | own-xml | 25.2 – 27.3 s | 97 – 98 MB | 0 |
| | own-tok | 7.9 – 8.7 s | 93 MB | 0 |
| | tealeg | 197 s (one run) | 6,017 MB | 0 |
| narrow, 1,000,000 × 5 | excelize | 46 – 61 s | 126 – 128 MB | 285 MB |
| | xlsxreader | 51 – 70 s | 108 – 133 MB | 0 |
| | own-xml | 21 – 24 s | 108 – 114 MB | 0 |
| | own-tok | 6.0 – 6.2 s | 79 MB | 0 |
| | tealeg | 111 – 122 s | 3,501 – 3,548 MB | 0 |

tealeg's second run at 300,000 rows was cut to keep the run inside its hour.

What the numbers say:

- **At 300,000 rows by 30 columns** (9 million cells): excelize about 134,000 cells a second, own-xml about 2.6 times that, own-tok about 8 times, about 1.1 million. **Run.** #335 measured excelize at about 100 s on the same file; it was 67 s here. The machine's load differs between the two days, which is the size of the noise.
- **The gap holds at every size.** At 1,000 rows own-tok took 0.03 s against excelize's 0.6 s; much of excelize's time on a small file is its open. **Run.**
- **excelize's temp disk starts above 16 MB of sheet XML.** Under that it holds parts in memory (`UnzipXMLSizeLimit`, #335), so the small files used none. **Run** (0 at 10,000 rows, 125 MB at 100,000).
- **The memory of the readers of scoot's own is the shared string table.** They hold it in memory; excelize copies it to temp disk once it is past 16 MB. This file has about 900,000 distinct strings (56 MB of XML); with 2.3 million (130 MB of XML, `big100mb.xlsx` from #335) own-tok peaked at 144 MB, one run. **Run** (the peaks), **read** (the design of each); how much of each peak is the string table was not measured.
- **The time of excelize, xlsxreader and own-xml is `encoding/xml`.** #335 profiled excelize at 70 per cent in `encoding/xml`; own-xml uses `RawToken`, which skips namespace work, and is 2.6 times faster; the hand tokenizer, which does no allocation per token, is 3 times faster again. That the gap comes from the XML parser is inferred from these numbers, not profiled here.

## Do they return the same values?

Every reader wrote every non-empty cell as row, column and value, and each file was compared line by line with excelize's. Date-formatted columns were converted for the comparison with xlsxreader, which gives text dates (see below). **Run.**

| File | xlsxreader | own-xml | own-tok | tealeg |
|---|---|---|---|---|
| `r1000` (30,030 cells) | same but 504 date-times | same | same | same |
| `r10000` (300,030) | same but 4,993 date-times | same | same | same |
| `r100000` (3,000,030) | same but 49,971 date-times | same | same | same |
| `r300000` (9,000,030) | same but 149,755 date-times | same | same | not checked |
| `narrow1m` (5,000,005) | same but 499,844 date-times | same | same | same |

Every reader found the same cells in the same places, and own-xml, own-tok and tealeg matched excelize's values on every cell. xlsxreader's differences are all in the date-time column, and at 100,000 rows every one was exactly one second: excelize's `ExcelDateToTime` rounds to the second, xlsxreader truncates. Its dates without a time all matched.

On the messy workbook of #335 (title rows, merges, error cells, formulas with and without saved values, an inline string, `00123`, a 20-digit number, padded text), own-xml and own-tok gave exactly excelize's 34 cells. xlsxreader differed only on the four date cells. tealeg panicked opening it. **Run.**

## What each reader lacks of what the map calls messy

| Need | excelize | xlsxreader | own pass (as written) |
|---|---|---|---|
| Stored value of a cell | yes, `RawCellValue` | **no for dates**: a date-formatted cell becomes `2024-12-31` or RFC 3339 text, seconds truncated, the serial lost | yes |
| Cell type (error, string, number) | only by loading the sheet whole | yes, but an error cell is `TypeString` | the `t` and `s` attributes are in hand; easy to keep |
| The 1904 date system | `GetWorkbookProps` | **ignored**: every date in a 1904 workbook is four years and a day early | one attribute of `workbook.xml`; easy |
| Merged cells | `GetMergeCells`, loads the sheet whole | none | `<mergeCells>` comes after the cells; one more pass, or read at the end of the stream |
| Named ranges | `GetDefinedName`, cheap | none | `workbook.xml`; easy |
| Excel tables | `GetTables`, loads the sheet whole | none | the sheet's relationships and `xl/tables/*.xml`; not written |
| Hidden sheets | `GetSheetVisible`, cannot tell hidden from very hidden | none: lists every sheet, says nothing | the `state` attribute; easy |
| Hidden rows and columns | rows in the stream; columns load the sheet | none | `<cols>` and the row's `hidden`; easy, not written |
| A password to open | yes, agile and standard | none: fails as a zip | none; would need excelize's decryption or the same code |
| A sheet cut short | **reads short, no error** | **reads short, no error, if the cut falls between rows**; an error inside a row | **error**, because it checks it reached `</sheetData>` |
| Corrupt bytes in the zip | **reads short, no error** | an error, this time | an error |

**Run** for the stored values, the 1904 dates, the cut sheets and the corrupt zip (on `r10000` damaged three ways and on `messy.xlsx` and `messy1904.xlsx`). **Read** for the rest: xlsxreader has no API beyond `Sheets`, `ReadRows` and `GetSheetFileForSheetName` (`file.go`, `rows.go`), converts dates in `getCellValue` with a fixed 1899-12-30 epoch (`date.go`), counts as dates only built-in formats 14 to 22 and custom formats (so 45 to 47 are missed; `styles.go`), and in `readSheetRows` discards the decoder's error between rows (`token, _ := decoder.Token()`).

One trap found in building the reader of scoot's own: **`encoding/xml`'s `RawToken` does not check that elements are closed**, so a sheet cut between two tags ends with `io.EOF` and no error. The first version of own-xml read the cut sheet short with no error, just as excelize does; checking that `</sheetData>` was seen fixed it. **Run.**

## A hybrid

excelize for everything about the workbook, a faster pass for the cells.

- **excelize's open is not free.** Opening `r300000` and asking for the sheet list, each sheet's visibility, the defined names and the workbook properties, reading no cell, took 3.9 to 4.3 s and 358 to 361 MB of temp disk, with peak memory 12 MB. It unzips the sheet to temp disk at open whether or not a cell is read (#335, `ReadZipReader`). **Run.**
- **The parts of the workbook that matter most to a messy read load the sheet whole in excelize**: `GetMergeCells`, `GetTables`, `GetColVisible`, `GetCellType`. Adding `GetTables` for the one sheet of `r100000`, which has no tables, raised that to 22 s and 1,549 MB of memory. **Read** (`workSheetReader` in each), and **run** for `GetTables`.
- **So the hybrid that works** is: the cells, merges, hidden rows and columns and cell types from scoot's own pass over the sheet; the sheet list, visibility, defined names and date system from `workbook.xml`, either by excelize or by the same small pass; Excel tables from their own small parts; and excelize kept for what is hard and rare, opening an encrypted workbook. That is a design suggestion from these findings, not something built or run.
- A pass of scoot's own also fixes two faults of #335 at no cost: it fails on a cut or damaged sheet, and it can report each cell's type and style from the attributes it already reads.

## Other pure-Go readers

All **read**, from GitHub on 27 December 2026.

| Library | Why not measured, or what was found |
|---|---|
| `tealeg/xlsx` | Measured (above) as the best-known alternative. Archived on GitHub. BSD-style licence. |
| `unidoc/unioffice` | A commercial product that needs a licence key to run (its README). Not measured. |
| `szyhf/go-excel` | Maps rows to Go structs by header name, on `encoding/xml`; 197 stars. It would be no faster than own-xml and adds a struct-tag model scoot does not want. Not measured. |
| `plandem/xlsx` | Last pushed November 2020. Not measured. |
| `360EntSecGroup-Skylar/excelize` | The old name of excelize. |

No other pure-Go reader was found that streams cells and is maintained.

## Not established

- **Workbooks saved by Excel itself.** Every file was generated. Excel writes things these readers were not tried on: shared formulas, rich text and phonetic runs in shared strings (own-tok and own-xml join rich runs and skip `<rPh>`, by design, untested), namespace prefixes, `x14` extensions.
- **A workbook with much more distinct text.** The memory of a reader of scoot's own grows with the shared string table, held whole. On the `big100mb.xlsx` of #335 (300,000 rows, a 130 MB string table), own-tok took 9.3 s and 144 MB, own-xml 36 s and 207 MB, one run each (**run**). A string table of several hundred MB was not tried.
- **Profiling** of the readers here; the attribution of time to `encoding/xml` is inferred.
- **The hand tokenizer's correctness** beyond these files. It skips CDATA and does not check that the XML is well formed; a product reader would need tests against real files, or `encoding/xml`'s `RawToken` at 2.6 times excelize's speed.
- **Reading cells in parallel.** All the readers are one stream per sheet. Decompression and tokenizing could be split across two cores; not tried.
- **Times on a quiet machine.** The load average was 14 to 18 throughout.

## Reproducing

```sh
cd spikes/xlsx-reader-speed
go build -o /tmp/spike .
/tmp/spike gen -rows 300000 -cols 30 -unique-text 3 -out r300000.xlsx
/tmp/spike gen -rows 1000000 -cols 5 -unique-text 1 -out narrow1m.xlsx
/tmp/spike read -reader own-tok r300000.xlsx        # excelize | xlsxreader | tealeg | own-xml | own-tok | excelize-meta | excelize-meta-tables
/tmp/spike read -reader own-tok -dump own.tsv r300000.xlsx   # every cell, for comparing readers; -sheet picks a sheet
```

`damage.py` makes the damaged copies of `r10000.xlsx`. `bench.sh` and `verify.sh` are the loops that produced the tables. The spike has its own `go.mod`; scoot's `go.mod` names none of these libraries. The branch is never merged.
