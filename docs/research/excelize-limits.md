# excelize's limits for reading large and messy workbooks

Research for issue #335, on map #333. Written 26 December 2026.

Every claim below says how it is known:

- **Run**: measured or observed by the throwaway program in `spikes/excelize-limits/` on this branch.
- **Read**: taken from excelize's source or documentation, or from GitHub, and not run.

The version is **excelize v2.11.1** (released 2 November 2026, the latest when this was written) throughout, with Go 1.27.5 on linux/amd64. The machine has 16 cores and 62 GB of memory. Every read used one core: `time` shows 105 to 110 per cent CPU.

## The answer in short

- The row iterator (`File.Rows`, then `Next` and `Columns`) is the only way to read a sheet of the design size. It holds memory flat at 130 to 250 MB. It is slow: about 100 seconds for 300,000 rows by 30 columns giving stored values, and about 260 seconds asking for displayed text. **Run.**
- Anything that loads a sheet whole costs gigabytes. `GetRows` took 700 MB and 275 seconds. A single `GetCellValue`, which also loads the sheet, took 4.7 GB and 130 seconds. Cell-by-cell calls (`GetCellType`, `GetCellStyle`, `GetCellFormula`, `GetMergeCells`, `GetColVisible`) all go through the same loading. **Run** for `GetRows` and `GetCellValue`; **read** for the rest.
- The iterator gives only strings. It does not say a cell's type or style, so in a stream a date serial cannot be told from a number, and the error cell `#DIV/0!` cannot be told from the text `#DIV/0!`. **Run.**
- **excelize does not notice a damaged file.** A workbook with corrupt bytes inside the sheet opened without error and the iterator stopped halfway, at row 150,150 of 300,001, with no error from any call. A sheet whose XML stops mid-row behaved the same. scoot would have to check the zip itself first, which costs about 3 to 4 seconds for a 100 MB file. **Run.**
- A file cut short (still being written) fails at open with `zip: not a valid zip file`. **Run.**
- It is pure Go (no cgo), so it changes nothing under ADR 0013. Its licence and its dependencies' are BSD 3-Clause, MIT and Apache 2.0. It is actively maintained, mostly by one person. **Read.**

## Test files

All made by the spike, never gathered.

| File | Shape | Size on disk | Inside the zip |
|---|---|---|---|
| `big300k.xlsx` | 300,000 data rows plus a header, 30 columns: an id, a date, a date-time, an amount, 3 columns of text new on every row, 7 columns of repeating text, 15 columns of numbers | 80 MB | sheet XML 325 MB, shared strings 56 MB |
| `big100mb.xlsx` | the same, but 7 columns of text new on every row | 92 MB | sheet XML 330 MB, shared strings 130 MB |
| `messy.xlsx`, `messy1904.xlsx` | a report sheet laid out for a human (title rows, a two-row header with merges, a total row, a footer), error cells, formulas with and without saved values, a hidden row and column, a hidden and a very hidden sheet, defined names | small | |

The big files are written by hand (`rawxlsx.go`) in the layout Excel saves: strings in the shared string table and dates as serial numbers carrying a date number format. excelize's own `StreamWriter` stores strings inline, which Excel does not, so it was not used for the files that were read. **Read** (`stream.go`, `setCellValFunc` writes `t="inlineStr"`).

## Memory and time

Each line is one fresh process. Peak RSS is `VmHWM` and `/usr/bin/time`'s maximum, which agreed. "Temp" is what excelize wrote to its temporary directory. **Run.**

| File | How | Values | Wall time | Peak RSS | Temp on disk |
|---|---|---|---|---|---|
| big300k (80 MB) | iterator | stored (`RawCellValue: true`) | 100 s | 129 MB | 403 MB |
| big300k | iterator | displayed text | 261 s | 129 MB | 403 MB |
| big300k | iterator, shared strings held in memory (`UnzipXMLSizeLimit` 1 GB) | stored | 97 s | 1,285 MB | none |
| big300k | `GetRows` | displayed text | 275 s | 707 MB | 403 MB |
| big300k | one `GetCellValue("B2")` | displayed text | 130 s | 4,713 MB | 381 MB |
| big100mb (92 MB) | iterator | stored | 136 s | 246 MB | 513 MB |

The `GetRows` and `GetCellValue` runs shared the machine with the 30-second write of `big100mb.xlsx` at their start. A 30,000-row file took 25 seconds for displayed text and 14 seconds for stored values, also while another read was running.

What the numbers mean:

- **Opening** takes 5 to 7 seconds. At open, excelize unzips every sheet and the shared string table bigger than `UnzipXMLSizeLimit` (16 MB by default) into its temporary directory, and holds smaller parts in memory. **Run** (open times) and **read** (`lib.go`, `ReadZipReader`). The temporary directory therefore needs roughly the file's unzipped size, about four to five times the file. It is set by `Options.TmpDir`, and `File.Close` removes the files. **Run**: none were left after `Close`.
- **The iterator's time** is mostly Go's `encoding/xml`. Profiling the stored-value read put 41 per cent of CPU in `xml.Decoder.Token` and another 29 per cent in decoding each cell element. **Run.**
- **Displayed text costs 2.6 times as much.** Formatting date cells dominates: in the profile, 47 per cent of CPU was `formattedValue`, most of it in the date-time format handler and a lookup of language information on every date cell. **Run.** scoot reads stored values and formats nothing, so the 100-second figure is the one that matters.
- **Keeping shared strings in memory does not help.** Raising `UnzipXMLSizeLimit` held the 56 MB string table in memory, cost ten times the memory and saved 3 seconds. **Run.** Above the limit, excelize copies the strings once into its own temporary file and reads each one back by offset (`getFromStringItem` in `rows.go`). **Read.**
- **Loading a sheet whole** builds a Go structure for every cell: 4.7 GB for 9 million cells, about 500 bytes a cell. It is cached on the `File`, so later cell calls on that sheet are fast, but the first one costs the whole sheet. **Run** (the size), **read** (`workSheetReader` in `excelize.go` stores it in `f.Sheet`).
- **The speed is a floor to plan around.** 300,000 rows by 30 columns is 9 million cells, about 90,000 cells a second on one core. The iterator is a single stream, so one sheet cannot be split across cores. **Run** (the rate), **read** (the single stream).

Built-in ceilings, **read** from `templates.go` and `excelize.go`: 1,048,576 rows (`TotalRows`; the iterator returns `ErrMaxRows` past it), 32,767 characters in a cell, and `UnzipSizeLimit`, the total unzipped size, 16 GB by default. A file over that fails at open.

## Stored value against displayed text

`Options.RawCellValue`, given at open or to each `Columns` and `GetCellValue` call, picks between them. **Run** for everything in this table, on `messy.xlsx`.

| Cell holds | Stored (`RawCellValue: true`) | Displayed (default) |
|---|---|---|
| 45657 with built-in format 14 (short date) | `45657` | `12-31-24` |
| 45658.75 with custom `dd/mm/yyyy` | `45658.75` | `01/01/2025` (the time is dropped) |
| 45659.5 with custom `yyyy-mm-dd hh:mm` | `45659.5` | `2025-01-02 12:00` |
| 1234.5 with format 2 (`0.00`) | `1234.5` | `1234.50` |
| 0.125 with format 10 (`0.00%`) | `0.125` | `12.50%` |
| boolean true | `1` | `TRUE` |
| shared string `00123` with text format `@` | `00123` | `00123` |
| `12345678901234567890` with General | `12345678901234567890` | `1.23456789012346E+19` |
| `1E+20` | `1E+20` | `1E+20` |

- Built-in format 14 is written US-style (`mm-dd-yy`), whatever locale the file was made in. `Options.ShortDatePattern` changes it: with `dd/mm/yyyy` the same cell gave `31/12/2024`. `CultureInfo` set to Chinese did not change it. **Run.** So displayed text is excelize's rendering, not what the user saw in Excel.
- **A bug in cell-by-cell reads:** a displayed-text read of a number with more than 15 significant digits rewrites the cached cell. After one, a stored-value read of the same cell returns `1.23456789012346E+19` and not `12345678901234567890`. The iterator is not affected, since it decodes afresh. **Run** (the order test) and **read** (`getCellDefault` in `cell.go` assigns to `c.V`). scoot must read stored values only, and never mix the two on one open `File`.

## Dates

- **A date is a number with a date format.** Excel stores dates as serial numbers in an ordinary numeric cell. `GetCellType` gives `CellTypeUnset` (0) for these cells, the same as any number; `CellTypeDate` is only for the rare cell with `t="d"`. **Run.**
- **Telling a date from a number** needs the cell's style: `GetCellStyle` gives the style index, and `GetStyle` gives its `NumFmt` id and, for a custom format, a `CustomNumFmt` string. excelize exports nothing that says whether a format is a date. scoot would have to judge the format code itself: built-in ids 14 to 22 and 45 to 47, and custom codes holding `y`, `m`, `d`, `h` or `s` outside quotes and brackets. **Run** (the style ids returned), **read** (the exported API in `cell.go` and `styles.go`).
- **The iterator does not give styles.** `Columns` returns `[]string` only. So in a stream, the only sign of a date is the displayed text, which is slow and US-shaped. The alternatives are loading the sheet whole (gigabytes), or reading the `s` attribute of each `<c>` element with scoot's own pass over the sheet XML. **Run** (`Columns` signature and output) and **read** (`rows.go`). Since the map has the author declare a column's type, scoot need not tell dates from numbers in a stream at all: a column declared a date converts the serial, and a declared number reads it as a number.
- **The 1904 date system** is the workbook's `date1904` flag. `GetWorkbookProps` returns it as `*bool`, which is **nil**, not false, when the workbook does not set it. Displayed text follows it (serial 45657 shows as `01-01-29` in a 1904 workbook). Stored values do not change. `ExcelDateToTime(serial, date1904)` converts: 45657 gives 2024-12-31 in the 1900 system and 2029-01-01 in the 1904 system. **Run.**
- Serial 1 in the 1900 system displays as `01-01-00`. Whether `ExcelDateToTime` handles serials below 61, around Excel's phantom 29 February 1900, was not checked.

## Formulas

- **The saved value is what both paths return.** A formula cell with a saved value gives that value (`F6` = `D6*2` gives `2469`). excelize never recalculates on read; it only calculates when `CalcCellValue` is called. **Run** (the value), **read** (`CalcCellValue` is a separate call).
- **A formula with no saved value** gives the empty string. The iterator keeps its place in the row (it does not shift later cells left). **Run.** So "a formula that was never calculated" and "an empty cell" look the same in a stream.
- **A string formula** (`t="str"`) gives its saved text. **Run.**
- `GetCellFormula` gives the formula text, but loads the sheet whole. **Run** (the text), **read** (it uses `workSheetReader`).

## Error cells

- An error cell (`t="e"`) gives its text, `#DIV/0!`, `#N/A` or `#REF!`, as both stored value and displayed text, from a constant or a formula. **Run.**
- `GetCellType` gives `CellTypeError` (3), but only by loading the sheet whole. In a stream, an error cell and a text cell holding `#N/A` are the same string. **Run.** For a declared numeric or date column this does not matter: the string will not parse and the run fails naming the cell, which is what the map wants. For a declared text column, an error would load as its text unless scoot reads the `t` attribute itself.

## Layout: merges, hidden parts, names and tables

All **run** on `messy.xlsx` unless marked.

- **Merged cells.** The iterator gives the value only in the top-left cell of a merge; the other cells are empty. `GetMergeCells` lists each merge as start, end and value (`A1:G1="Monthly report"`, `B6:B7="North"`), but loads the sheet whole. The merges are stored after the cell data in the sheet XML, so a stream reaches them last (**read**, from the layout of the sheet XML).
- **Hidden rows.** `Rows.GetRowOpts().Hidden` is true for a hidden row during the stream. `GetRowVisible` gives the same, by loading the sheet.
- **Hidden columns.** Only `GetColVisible`, which loads the sheet. The `<cols>` element is at the top of the sheet XML, so a pass of scoot's own could read it cheaply. **Read** (the XML layout).
- **Hidden sheets.** `GetSheetVisible` gives false for both hidden and very hidden sheets and does not tell them apart. `Rows` opens both like any other sheet. A missing sheet gives `ErrSheetNotExist`, which `errors.As` matches.
- **Defined names (named ranges).** `GetDefinedName` lists every name with `RefersTo` and `Scope` (`Workbook` or the sheet name), including a broken one (`RefersTo: #REF!`) and Excel's own hidden `_xlnm._FilterDatabase`. scoot would parse `RefersTo` itself into a sheet and range. It comes from `workbook.xml` and is cheap.
- **Excel tables.** `GetTables(sheet)` gives each table's name and range (`Orders`, `C3:D5`). Run on a table made by excelize's `AddTable`, not one saved by Excel. `ShowHeaderRow` came back nil. The table's column names and whether it has a totals row are not exported. **Read** (the `Table` struct in `xmlTable.go`). Reading a table is then reading its range with the iterator.

## Password-protected workbooks

excelize opens a workbook encrypted with a password to open (an OLE container around the encrypted package), given `Options.Password`. Both the "agile" and "standard" encryption schemes are handled; "extensible" is not. **Read** (`crypt.go`, `Decrypt`). On a file encrypted by excelize itself (agile, AES), **run**:

| Password given | Result |
|---|---|
| right | opens and reads |
| wrong | `ErrWorkbookPassword` ("the supplied open workbook password is not correct") |
| none | `zip: not a valid zip file`, which does not say the file is encrypted |

So scoot should detect the OLE signature (`D0 CF 11 E0 A1 B1 1A E1`) itself and say "encrypted, no password given". The same signature starts a legacy `.xls`, so the message cannot be sure it is encryption without opening the container. When decryption fails outright, excelize returns `ErrWorkbookFileFormat`. **Read** (`openReaderAt` in `excelize.go`).

Decryption is done in memory: the whole file is read and the decrypted package is held as one byte slice before unzipping. **Read** (`openReaderAt`). An encrypted 100 MB workbook was not measured. A file Excel encrypted was not tried. A sheet or workbook protected against editing (not against opening) is not encryption and reads like any other file. **Read** (it is only XML elements).

## Damaged and half-written files

**Run**, on cut copies of `messy.xlsx` and `big300k.xlsx`, and a file made to be wrong:

| File | What excelize did |
|---|---|
| cut to 0, 50 or 99 per cent (small) | open fails: `zip: not a valid zip file` |
| cut to 50 or 99.9 per cent (80 MB) | open fails: `zip: not a valid zip file` |
| zip whole, 64 bytes flipped in the middle of the compressed sheet | **opens with no error; iterator stops at row 150,150 of 300,001; `Columns`, `Rows.Error` and `Close` all give nil** |
| zip whole, sheet XML ending mid-row | **opens; iterator gives 1,001 rows, the last one partial; no error anywhere** |

A file still being written lacks the zip's central directory, which is written last, so it fails at open. **Run** (the cut files) and **read** (the zip format). That case fails cleanly, as the map asks.

Corruption inside the file does not. **Read**, why: `readFile` in `lib.go` copies a part with `_, _ = io.Copy(...)`, discarding the decompression and checksum error, and `Rows.Next` and `Columns` in `rows.go` call `decoder.Token()` and discard its error. A bad part or bad XML ends the sheet early and quietly.

What scoot can do about it, **run**: Go's own `archive/zip`, reading every part to the end, checks each part's CRC. It read the 80 MB file in 3.0 seconds and the 92 MB file in 3.7 seconds, and on the corrupted file it failed with `unexpected EOF` in the sheet. A pass like that before excelize opens the file would catch a damaged zip. It would not catch well-formed zip parts holding bad XML, which only a parser that keeps its errors would catch. Comparing the iterator's last row number with the sheet's `<dimension>` would catch some of those cases, but that was not tried.

## Licence, build and maintenance

All **read**.

- **Licence.** excelize is BSD 3-Clause. What it pulls into a reading build: `xuri/efp` and `xuri/nfp` (BSD 3-Clause), `richardlehane/mscfb` and `richardlehane/msoleps` (Apache 2.0, for the OLE container of encrypted files), `tiendc/go-deepcopy` (MIT), and `golang.org/x/crypto`, `x/net` and `x/text` (BSD 3-Clause). From the `LICENSE` files in the module cache. excelize's `go.mod` also names `golang.org/x/image`, which a reading build did not pull in, and `testify` for its tests.
- **Pure Go.** No file in excelize or these dependencies has `import "C"`. It adds no C library and leaves the glibc and `libstdc++` floor of ADR 0013 where DuckDB puts it. It needs Go 1.26 or later (`go.mod`); scoot is on 1.27.5.
- **Maintenance.** Repository `qax-os/excelize`, 21,000 stars, not archived, last pushed 26 December 2026. Releases: v2.9.0 (October 2024), v2.9.1 (May 2025), v2.10.0 (October 2025), v2.10.1 (February 2026), v2.11.0 (July 2026), v2.11.1 (November 2026). More than 100 commits in the six months to 26 December 2026; 186 open issues. One maintainer, `xuri`, has 970 contributions; the next has 9. It is active, and it depends on one person.

## Not established

- Workbooks saved by Excel itself. Every file here was generated, by hand or by excelize. Excel's own files add things (shared formulas, rich text in shared strings, `x14` extensions, a `calcChain`) that were not tried.
- A file Excel encrypted, and an encrypted file near 100 MB (memory of in-memory decryption).
- `.xlsm` files. They are the same format with a macro part; not opened here.
- How `ExcelDateToTime` treats serials below 61, and negative or huge serials.
- Excel tables saved by Excel, their column names and totals rows.
- How excelize behaves when the temporary directory is full or not writable.
- Whether reading the sheet XML with a parser of scoot's own (for styles, cell types and hidden columns in one pass) would be faster than the iterator. Profiling says the iterator's time is in `encoding/xml`, so a faster XML reader would be the only route; none was tried.
- Several sheets read at once from one `File`, and whether that is safe.

## Reproducing

```sh
cd spikes/excelize-limits
go build -o /tmp/spike .
/tmp/spike gen-big -rows 300000 -cols 30 -unique-text 3 -out big300k.xlsx
/tmp/spike gen-big -rows 300000 -cols 30 -unique-text 7 -out big100mb.xlsx
/usr/bin/time -v /tmp/spike read -mode iter -raw big300k.xlsx    # also: -mode getrows | cellvalue, -xml-limit N, -cpuprofile f
/tmp/spike messy -dir out -big big300k.xlsx                      # prints everything in the messy, password and damaged-file sections
```

The spike has its own `go.mod`; scoot's `go.mod` does not name excelize. The spike is never merged.
