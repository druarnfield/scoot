# PROTOTYPE: scoot's own workbook reader, on the real and messy workbooks (#381)

Throwaway code for issue #381 on map #333. It is not product code and this branch is never merged. It is a Go module of its own, so scoot's `go.mod` names none of it.

The question: does a polished reader of scoot's own (ADR 0027), with ADR 0026's conversion, hold up on the real public workbooks and the generated messy ones?

**The answer: yes, and ADR 0027 stands as written.** Every claim below says how it is known: **run** (measured here), **judged** (my inference), or **not run**.

## What is here

| Directory | What | Lines, tests apart |
|---|---|---|
| `xlsx/` | The format reader: zip, parts, shared strings, styles, tables, the sheet tokenizer | 2,277 |
| `xlsx/ref_xml.go` | The same reading through `encoding/xml`, for the tests | 211 |
| `ooxmlcrypt/` | Decryption, standard and agile, with its own compound-file reader | 884 |
| `conv/` | ADR 0026's conversion into typed columns | 2,366 |
| `numfmt/` | A stored number as Excel shows it, for a text column | 1,226 |
| `cell/` | The two types the reader and the conversion share | 39 |
| `cmd/wbr/` | `dump`, `bench`, `convert` | 458 |
| `proof/` | `arbiter.py`, an independent reading in Python, and the comparison | 561 |
| `numfmt/secondopinion/` | excelize beside the renderer, in a module of its own | 506 |

About 6,800 lines of Go that the build would own, and about 2,500 lines of tests. The only dependency is `github.com/klauspost/compress` v1.21.0, for the inflate.

```sh
go test ./...                                    # 80 s; the real-file tests skip where the files are absent
go build -o /tmp/wbr ./cmd/wbr
/tmp/wbr dump FILE                               # every fact the reader gives, a line each
/tmp/wbr bench [-verify] [-layout] FILE          # what a read costs
/tmp/wbr convert -types 'nvarchar(20);date;int' -first 5 FILE
python3 -I proof/run.py /tmp/wbr out.jsonl DIR…  # reader, encoding/xml and arbiter on every workbook under DIR
python3 -I proof/summary.py out.jsonl
```

The public workbooks are fetched as the real files research says (`spikes/real-excel-files/fetch.py` on branch `research/real-excel-files`) and are never committed. They are untrusted: keep them outside the repository.

## 1. Does it give what ADR 0026 needs, and does it agree with an independent parser?

For every cell the reader gives its address, its kind (number, text, boolean, error, a formula with no saved value, and one more: a strict workbook's ISO date), its stored value and its number format code; for the workbook the date system, sheets with their state and kind, defined names, Excel tables, and for each sheet its merged cells, hidden rows and hidden columns.

`proof/arbiter.py` reads the same facts with Python's `zipfile` and expat, with namespaces on. It shares no code with the Go reader. The two write the same lines, and the comparison is of bytes. **Run:**

| Set | Workbooks | Cells | Same in every line | Refused by both | Other |
|---|---|---|---|---|---|
| The 44 public files of ADR 0027 | 44 | 5,481,657 | 43 | 1 | 0 |
| POI, calamine and excelize test files | 485 | 1,189,447 | 453 | 29 | 3 |
| The generated messy workbooks, and the 400,000-row ledger | 20 | 10,401,724 | 16 | 4 | 0 |

- **No cell differed on any workbook**, in value, kind, number format or place. Nor did any merge, table, name, hidden row or column, or date system.
- **The tokenizer and the `encoding/xml` reading agreed on all 549.**
- The one of the 44 that both refuse is `calamine-empty_s_attribute`, a file made to carry `s=""` on every cell. ADR 0027 says a cell whose attributes will not parse fails the run. It does, naming cell A1.
- The 29 refused by both in the wide set are fuzzer output, files with no zip directory, four XML bombs (a DOCTYPE, refused by name), encrypted files that are themselves damaged, the 2006 beta format, a boolean cell holding `FALSE`, and a cell reference of `B`. The four messy ones are the four that are not workbooks. `proof/results.tsv` has a line for each.
- The other 3: a zip whose local header names a part differently from its directory (Python refuses, Go's zip reads by the directory; the cells are right); a zip with two parts of one name (the reader refuses, by choice); and a workbook made to repeat a million-character string, where the reader refuses row 0 in 0.04 s and the arbiter's dump passed 4 GB.
- The ten faults of the rough reader and the four of the prior-art research are each mended, with a made-up workbook for each in `xlsx/fault_test.go` (64 cases).

**What the arbiter does not prove.** I wrote both from one reading of the standard, so a rule I have wrong is wrong in both. Three such rules are choices, listed for the owner in the ticket. excelize was the third opinion for the values in the earlier research and was not run again here. Nothing was opened in Excel.

**"As shown".** A text column reads a number cell as Excel shows it (ADR 0026), which needs a renderer for Excel's number format language. **Run**, over 1,630,920 number cells of 483 workbooks: `numfmt/` rendered all but 72 (0.004 per cent), and agreed with excelize on 99.05 per cent. Where they differ excelize is wrong by the standard in every class but one (**judged**, with Excel's own recorded outputs from the SheetJS test tables agreeing on 19.5 million date and time cases). The exception is a real question, not a fault: see the ticket.

## 2. Does it fail cleanly, naming the place?

**Run**, in `xlsx/fault_test.go` and `ooxmlcrypt/*_test.go`:

- **A sheet or the shared strings cut at every byte** (1,400 cuts, checksum made right again): every one fails, by both readings. None reads short.
- **The file itself cut at every 7th byte:** every one fails.
- **A checksum that does not match, a part over the limit, a zip bomb of 64 MB in 65 kB:** each fails and names the part. The limits are 4 GB for a sheet and 1 GB for the shared strings, checked against the declared size before the part is opened; `archive/zip` stops a part that inflates past it.
- **Not a workbook:** an empty file, a web page, Excel's lock file and a cut zip each get their own sentence.
- **Encrypted:** all 11 real encrypted files that are whole decrypt to the same bytes as `msoffcrypto-tool`, the Excel for Mac one included. A wrong password, no password, an unsupported scheme and a damaged file are four different failures. An agile file with any byte changed fails on its integrity check before anything is decrypted.
- **Every failure names the workbook, the part and the cell or row**: `workbook "…", part xl/worksheets/sheet1.xml, cell B2: a number cell holding "12,5"`.
- **4,000 random changes to a small sheet:** the two readings never gave different cells. The tokenizer read 640 that `encoding/xml` refused (a name with a bad character, a wrong encoding name in an attribute it does not read). It is laxer about XML it has no use for; see the ticket.

Two things found on the way:

- **Standard encryption has no integrity check.** A flipped bit becomes 16 wrong bytes, and the zip's checksums catch it in a part's contents, but **not in a part's name**. So the reader must read every part it uses to its end, and fail on a part that is missing.
- **A checksum is only checked when a part's end is reached**, which for a sheet is after its last row has been handed on. To fail "before a row reaches the extract table" needs either a pass over every part first (`bench -verify`: **1.15 s** on the ledger) or an extract that is thrown away on failure, which ADR 0015's table function already gives.

## 3. What does a design-size workbook cost?

The ledger: 400,000 rows by 30 columns, 10.4 million cells, 97 MB, 513 MB of sheet XML, with titles, blank rows and a total. One core (`GOMAXPROCS=1`), AMD EPYC virtual machine, shared: the load average was 5 to 11, so times are indicative. **Run:**

| What | Time | Peak memory | Temp disk |
|---|---|---|---|
| The reader alone, to the last cell | 6.7 – 7.4 s | 4 MB | 0 |
| The reader and the conversion into typed columns (18 text, 9 decimal, a date, an integer) | **7.4 – 7.8 s** | **7 MB** | 0 |
| The same, every column read as text, 4.4 million numbers shown through their format | 9.4 s | 8 MB | 0 |
| Checking every part's checksum first | + 1.15 s | | |
| A first pass for the merged cells, which stand after the rows in the file | + 1.3 s | | |
| The same workbook encrypted (agile, AES-256, SHA-512) | 14.1 s at load 9 | 197 MB | 0 |
| Go's own inflate in place of klauspost's | 8.9 s for the reader alone | | |
| The real retail workbook, 541,909 rows by 8, with its types | 5.0 – 5.2 s | 13 MB | 0 |

- **The converted ledger is byte for byte the expected table** of the messy workbooks prototype, all 400,000 rows. The encrypted copy gives the same.
- That is about 1.5 million cells a second on one core with the conversion in it, against excelize's 67 to 100 s for the smaller sheet of the earlier research. The conversion costs under a second of it.
- The memory does not grow with the sheet: the ledger writes its text inline. A workbook with a large shared string table holds that table (the earlier research: 45 MB for 900,000 strings). An encrypted workbook is held whole, decrypted, in memory, as ADR 0027 says: twice its size at the peak.
- **Not run:** the rows into DuckDB. ADR 0015 measured that hand-off for the database kinds; the speed floor of ADR 0027 runs to the last row in the extract table, so its figure still waits for the build.

## 4. How much code, and what should the spec say?

In the ticket's answer. In short: 6,800 lines, most of it not the reader; the build order of ADR 0027 holds, with "as shown" as a fourth piece that ADR 0027 does not name.

## Not established

- **Nothing was opened in Excel or LibreOffice.** Neither is on the machine.
- **openpyxl's test files** were not fetched this time (the earlier research ran them); the wide set here is POI, calamine and excelize at the same commits.
- **The declared read** (finding the table, the header, the rows to drop) is the declaration prototype's (#347) and is not built here. `convert` takes a type per column and a first row. So the messy workbooks were proved cell for cell, and only the ledger and `rebates-never-calculated` as tables.
- **Blocks of rows on several goroutines** were left out, as the research advised. The sheet loop is one function over a window with its state in one struct, so it stays possible.
- **arm64 and Windows.** Everything ran on linux/amd64.
- **A real encrypted workbook of size.** The large one was encrypted here by `msoffcrypto-tool`.
- **Quiet-machine timings.**
