# Scoot reads a workbook with a format reader of its own

The Excel format reader was to be excelize. Scoot instead reads `.xlsx` and `.xlsm` workbooks with Go code of its own, from the zip to the cell, decryption included, and excelize is not in the binary. Where ADR 0020 says excelize, read "the Excel format reader"; its argument, that Excel is read in Go, stands.

ADR 0026 lists what the format reader must give for each cell: its stored value, its kind, its number format, the workbook's date system and its address. The choices were judged against that list first.

- **excelize as released does not give the list.** Its row iterator returns a stored value and no kind or number format, so text that reads `TRUE` or `#N/A` cannot be told from a boolean or an error cell. The call that gives a cell's kind loads the sheet whole: 700 MB to 4.7 GB for a sheet of 300,000 rows by 30 columns.
- **A changed copy of excelize, held in the repo as ADR 0019 holds the drivers,** could give the list. Scoot would also have to mend three faults that were measured: a cell whose attributes will not parse is dropped with no error, a sheet cut short reads short with no error, and the right password is refused on a workbook encrypted by Excel for Mac. It would keep excelize's speed and temp disk, and scoot would carry changes to a large library kept mostly by one person.
- **A reader of scoot's own** has the whole list in the attributes it already reads. A rough one read the 300,000 by 30 sheet in about 8 seconds against 67 for excelize's iterator, and a real workbook of 541,910 rows in 3.6 seconds against 30 to 35, with no temp disk against about 400 MB. It returned no wrong number on 27 public workbooks saved by Excel, but was not fit for files in general: ten faults were listed and none was mended.

The second choice has scoot own a reader anyway, the slower one and somebody else's. Scoot takes the third.

## What scoot owns

- **The container.** `archive/zip`, the workbook part found through the package's relationships, part names matched whatever their case.
- **The workbook's parts.** Sheet names and whether each is hidden, defined names, the date system, number formats from the styles, the shared strings (held in memory), Excel tables, merged cells, hidden rows and columns.
- **The sheet's cells,** through a tokenizer written by hand for the XML that spreadsheet writers emit. It is the source of the speed: the same reader on `encoding/xml` was 2.6 times excelize on a generated sheet and little faster than it on a real one. The tokenizer sits behind one seam, and a reading through `encoding/xml` is kept in the tests only.
- **Decryption,** of the standard and agile schemes, written from Microsoft's published format on Go's own crypto. The decrypted workbook is held in memory and never written to disk. With no password declared, scoot tries the fixed password under which Excel encrypts a workbook that opens without a prompt.

- **The number as shown.** ADR 0026 has a text column read a number cell as Excel shows it, so scoot renders a stored number under the cell's number format itself. It renders what it can do exactly and fails on the rest, naming the format: a fraction, a `[DBNum]` format, an era year, a built-in format with no code in every language. ADR 0029 has its rules.

Turned down for decryption: calling excelize's exported `Decrypt` alone. It would bring the whole library into the binary for one function and keep the Excel for Mac fault, whose message says the password is wrong.

## How it is proved

- **In the pull-request suite:** the generated messy workbooks, and a small generated workbook for every fault found in a real file. Each is read by the tokenizer and through `encoding/xml`, and the two must agree.
- **Outside it,** because it needs the network and about three and a half minutes: 44 public files, fetched against checksums and never committed, compared cell by cell with a parser that shares no code with any Go reader. excelize may be read beside them as one more opinion, from a Go module of its own, so scoot's `go.mod` never names it. The Excel format does not ship until this comparison passes on every file.

## Consequences

- **Nothing is read short and nothing is skipped.** A zip entry whose checksum does not match, a sheet that ends before `</sheetData>`, XML the tokenizer cannot follow, a cell whose attributes will not parse and a shared string index past the end of the table each fail the pipeline run, naming the data file and the part. A zip entry's checksum is known only at the entry's end, which for a sheet is after its last row has been handed on, so scoot makes no pass over the parts first: the failure fails the statement that fills the extract table, and that leaves no extract table (ADR 0015).
- **What a spreadsheet writer does not write is refused, naming the cell or the part:** two zip entries of one name, a row or a cell that stands out of order or twice, a cell whose reference names another row, a boolean cell that holds anything but `1`, `0`, `true` or `false`, a number cell that holds no number, a DOCTYPE, and any encoding but UTF-8. A rule is relaxed only for a real workbook from a real writer, with a generated workbook beside it.
- **The tokenizer checks the XML it reads and no more.** In a sheet's cells it follows the elements it knows; elsewhere each element must be closed by its own end tag. A name with a character XML forbids, in an element it has no use for, is not noticed.
- **Every part scoot uses is read to its end, and a part that is named and not there fails.** The older, standard encryption has no check of its own, and a zip's checksum covers an entry's contents but not its name.
- **Merged cells stand after the rows in a sheet part.** A read that needs them to find its header passes over the sheet once more first, stepping over the cells, and fails if the second pass finds other merges.
- **A workbook that unpacks past a fixed limit is refused** with a message that gives the limit: one on the shared strings' total size and one on a sheet part's unpacked size, both set well above the design size when the reader is built. No key raises them at first.
- **A cell of empty text is told from a cell that is not there,** which excelize's iterator cannot do. For a blank row, `ends_at_blank_row`, `fill_down` and `every_row_has`, a cell of empty text or of spaces only is blank. As a value, a cell that is not there loads as NULL whatever its column's type, and a cell of empty text follows ADR 0026's rule for a cell of spaces: empty text in a text column, NULL in any other. A formula with no saved value is neither, and fails as ADR 0026 says.
- **Strict Open XML is read.** There a cell may be of kind date and hold ISO text; that text is its stored value and a date column takes it.
- **An `.xlsm` workbook is read and its macros are never opened.** A chart sheet or macro sheet is not a sheet a pipeline can read: a sheet pattern passes over it, and naming one fails.
- **Workbooks from other writers are read to the standard,** but the proof covers only the files in the set, which were saved by Excel but for a few.
- **There is a speed floor for a sheet of design size,** measured from opening the workbook to its last row in the extract table. Its figure is set when the reader and ADR 0026's conversion first run together, since the conversion's cost is not measured.
- **The build order:** the reader first, as a package behind one interface and proved alone; then the conversion; decryption last. Until decryption is built an encrypted workbook fails with a message that says it is encrypted.
- **Scoot must keep right** what a library kept for it: the tokenizer, shared strings with rich text and phonetic runs, `_x000D_` escapes, line endings, namespace prefixes, both date systems, and decryption, which has only small encrypted workbooks to be proved on.

## What a prototype of the whole reader showed

A prototype of the reader, the conversion and decryption (branch `prototype/workbook-reader`, issue #381) was run before the build, and this record stands as it was written, but for the points above that came from it.

- **It agreed with a parser that shares none of its code** on every cell, in value, kind, number format and place: the 44 public files, 485 more test workbooks and the generated ones, 17.1 million cells. Where a workbook was not read, both refused it. The tokenizer and the reading through `encoding/xml` agreed on all of them.
- **A sheet cut at every byte failed every time,** and so did the data file cut short.
- **A sheet of 400,000 rows by 30 columns, 97 MB, was read and converted into typed columns in about 7.5 seconds on one core, in 7 MB of memory, with no temp disk.** The rows into DuckDB were not in that figure, so the speed floor is still set in the build.
- **Decryption gave the same bytes as another implementation on every real encrypted workbook that was whole,** the one from Excel for Mac included. A workbook of design size, encrypted, held about twice its size in memory.
- **It is about 6,800 lines of Go:** the reader 2,300, the conversion 2,400, the number as shown 1,200, decryption 900.

**What reopens this:** a class of real workbook the reader gets wrong that the real-file comparison cannot be made to catch.

## Amendment: the rows of an encrypted workbook are not written to disk either

*Added 29 December 2026, decided with the owner on 28 December 2026 (#394).*

The decision says that the decrypted workbook is never written to disk. That was true of the workbook and not of its rows: they go into the extract table, and where DuckDB ran short of memory it spilled them to `SCOOT_TEMP_DIR` in the clear.

**A pipeline that declares `excel.password` is run, previewed and drafted on a DuckDB of its own that has no temp directory.** The run says so in an INFO line. The other pipelines of the run keep the one they share.

- **The cost is memory.** The rows must fit in memory with the load. A pipeline run that would have spilled fails instead, with the target untouched and a message that names `SCOOT_MEMORY_LIMIT`.
- **It rests on what DuckDB does and not on what it promises.** With an empty `temp_directory` its buffer manager has no file to write and fails for want of memory; that was read in its source at v2.0.1 and is not in its documentation. Two tests hold it at an upgrade: `TestADuckDBWithNoTempDirectoryFailsWhatDoesNotFitInMemoryAndWritesNothing` (`internal/duck`) and `TestTheRowsOfAnEncryptedWorkbookNeverReachTheTempDirectory` (`internal/workbook`). Each first shows that the same rows do spill where they may. Both run on Linux and on Windows.
- **A fetched copy is still written** under `SCOOT_TEMP_DIR`, encrypted as the source has it.
- **Outside scoot:** what the operating system writes to its swap, and a core dump.
- **Not covered:** a workbook that opens with Excel's fixed password under a pipeline that declares no password. It is read as any other workbook, and its rows may spill.

Also since the decision: a declared password that does not open a workbook is followed by Excel's fixed password before the run fails, so a file set under one `password` may hold a workbook that only its structure's protection encrypted.

DuckDB's own encryption of its temp files was no way round: it does not work without the `httpfs` extension, and scoot loads none.
