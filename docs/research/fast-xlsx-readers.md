# What do the fastest spreadsheet readers in any language do that scoot's own reader could borrow?

Research for issue #379, on map #333. Written 27 December 2026. It builds on the reader speed research (`docs/research/xlsx-reader-speed.md` on branch `research/xlsx-reader-speed`) and the real files research (`docs/research/real-excel-files.md` on branch `research/real-excel-files`), and does not repeat them. It does not reopen the choice of reader.

Every claim says how it is known:

- **Read**: taken from a library's source, its documentation or a paper, and not run here.
- **Run**: measured or observed with the throwaway spike in `spikes/fast-xlsx-readers/` on this branch.
- **Judged**: my inference from the two.

"The rough reader" is `own-tok` (`tok.go`) from the reader speed research, copied unchanged. The machine is an AMD EPYC virtual machine with 16 cores, shared; the load average was 4 to 7 during the runs, so times are indicative. Go 1.27.5.

## The answer in short

- **The rough reader already keeps up with the best known one.** On the same three files, calamine (Rust) read 0.8 to 1.1 million cells a second and the rough reader 0.7 to 1.2 million, each on one core. **Run.** Nothing here argues against a hand-written tokenizer over `archive/zip` with the shared strings in memory; all the fast readers are a version of it.
- **Two cheap changes make it 2.1 to 2.4 times faster on the same one core**, with the same cells (**run**):
  1. **Swap the inflate, keep `archive/zip`.** `github.com/klauspost/compress/flate` v1.21.0 inflated a sheet at 370 to 760 MB/s where Go's own did 135 to 254, 2.7 to 3 times as fast. It is one call to `RegisterDecompressor`, pure Go in that release, under a BSD licence. scoot already has the module at v1.19.2, where the gain is only about 1.4 times.
  2. **Tokenize inside a sliding window**, so that a tag or a value is one slice of the buffer, never copied byte by byte, and **keep the shared strings in one arena** with offsets. 1.4 to 1.7 times faster, and about half the memory on the file with the most strings (45 MB against 84).
- **More cores buy more, at more work.** Inflating on a second goroutine: up to 1.3 times more. Reading the shared strings beside the sheet: up to 1.3 times, only where the table is large. Tokenizing blocks of rows on 2 to 4 goroutines: 5 to 11 million cells a second in all, about 6 to 9 times the rough reader. This last is what the fastest published design (SheetReader) does. **Run.** It pays only if what takes the cells is as fast.
- **What does not carry over**: SIMD in the tokenizer beyond what `bytes.IndexByte` gives, inflating one deflate stream in parallel, and reading strings only when a cell asks for them, which saves time but hides a damaged table.
- **The fast readers are often fast and wrong.** On a sheet cut short after a whole row, SheetReader returned half the cells and reported success, and SheetJS returned an empty sheet with no error; calamine gave an error. **Run.** Copy their speed, not their checks.
- **Four faults in the rough reader** to fix in the build, found by reading what others guard against (**run**): a shared string table cut short is accepted; an empty `<si/>` shifts every later string by one, so cells get the wrong text with no error; a hostile `uniqueCount` panics; a column reference of 40 letters gives a negative column.

## What each technique is worth

Measured by adding one at a time to the rough reader. Three runs each, wall time. Every variant that was hashed gave the same cells as the rough reader on all three files (**run**).

| Reader | 300,000 × 30, 900,000 distinct strings | 1,000,000 × 5, 1,000,000 distinct strings | Online Retail: 541,910 × 8, saved by Excel |
|---|---|---|---|
| The rough reader | 8.3 – 9.2 s | 5.1 – 6.9 s | 3.5 – 4.3 s |
| + sliding window, no copies, arena | 6.0 – 6.4 s | 3.7 – 4.1 s | 2.3 – 2.4 s |
| + klauspost inflate | **3.7 – 4.2 s** | **2.4 – 2.5 s** | **1.6 – 1.7 s** |
| + inflate on its own goroutine | 3.0 – 3.2 s | 2.1 – 2.2 s | 1.6 – 1.7 s |
| + shared strings beside the sheet | 2.6 – 3.2 s | 1.6 – 1.8 s | 1.4 – 1.5 s |
| + rows tokenized on 2 goroutines | 1.3 – 1.4 s | 0.9 – 1.0 s | 0.7 s |
| + rows tokenized on 4 goroutines | 1.0 – 1.1 s | 0.8 – 1.1 s | 0.4 – 0.8 s |
| calamine 0.41.0, for comparison (2 runs) | 9.0 – 9.5 s | 5.8 – 6.0 s | 3.9 – 4.0 s |

The bold row is one core. In cells a second it is 2.0 to 2.6 million, against 0.7 to 1.2 for the rough reader. Peak memory: 84 → 45 MB, 72 → 48 MB and 8 → 4 MB; the 4-goroutine version used 60, 65 and 21 MB.

The work per cell is only to count it and its length. No number was parsed, no date converted and no row written anywhere, so a finished reader will be slower. calamine's figure does include parsing numbers and noticing date formats, so the comparison flatters scoot a little.

A profile of the rough reader on the first file put 31 per cent of the time in inflate, 49 per cent in reading tags a byte at a time, and 9 per cent in making a string for each cell (**run**). The three cheap changes answer those three in turn.

### Cheap wins

| Technique | Who does it | Worth | Notes for Go |
|---|---|---|---|
| **A faster inflate** | calamine through `zlib-rs` (**read**, the `zip` crate's default) | About 2 s of the rough reader's 8 to 9 on the first file; see the table | `z.RegisterDecompressor(zip.Deflate, …)` on the reader. `archive/zip` still checks the CRC-32 and the size, so a fault in a young inflate would be loud. The speed is new in v1.21.0, of 14 December 2026. The library's main branch has since added assembly for amd64 and arm64, with a `noasm` build tag; the release measured here has none (**read**) |
| **A window that slides**, with tags and values as slices of it | SheetReader parses in place (**read**); quick-xml copies into a buffer, but by whole runs found with `memchr` (**read**) | With the arena, 1.4 – 1.7 times | Keep the unread tail, move it to the front, read on. Cap the window, or one endless tag grows it for ever. Slices die at the next read, so row, column and type must be taken as numbers at once |
| **Match only the few names that matter, and skip the other attributes** | SheetReader (**read**); Sylvan does the same with a name table keyed on length (**read**) | In the window's figure | A `switch` on length and first byte. The rough reader copied every tag's name |
| **Shared strings in an arena**: the text end to end in blocks, with a 4-byte offset each | DuckDB's extension uses an arena (**read**) | About half the memory; the time is in the window's figure | A Go `string` is 16 bytes of header and an allocation; the arena leaves the garbage collector nearly nothing to scan. calamine, xlsxio and Sylvan keep one string each (**read**) |
| **No string per cell** | calamine lends the cell a reference to the shared string (**read**); Sylvan keeps the raw characters and converts when asked (**read**) | In the window's figure | Pass `[]byte`, valid until the next call |
| **A short path for numbers** | All the fast ones use a fast float parser: `fast-float2` (calamine), `fast_double_parser` (SheetReader) (**read**) | 40 – 75 ns a number with `strconv.ParseFloat`, 9 – 26 ns with a short path for up to 15 digits; long ones cost 110 – 130 ns either way (**run**) | Go's own parser is a modern one, so this is small: 0.05 s per million cells. The short path agreed with `strconv` bit for bit on 2 million numbers (**run**). Only for columns read as floats: a decimal column should be read from the text |
| **Parse only the columns asked for** | Sylvan: summing one column took 137 ms against 162 ms for all (its own [benchmark](https://github.com/MarkPflug/Benchmarks/blob/cda31f7/docs/ExcelReaderBenchmarks.md), **read**) | Up to about 15 per cent there | Cells of an undeclared column still have to be stepped over |

### Large work

| Technique | Who does it | Worth | Why it is large |
|---|---|---|---|
| **Inflate on its own goroutine** | SheetReader, a ring of 1,024 buffers of 32 kB (**read**) | 1.3 times on the first file, nothing on the Excel-saved one, once the inflate is fast; 1.7 times with Go's own inflate (**run**) | Small to write, but it needs a clean stop on cancel and on error, and `io.ReadFull` hides a cut stream (it turns an early end into the same error) |
| **Shared strings beside the sheet** | SheetReader (**read**); its paper gives about 30 per cent less time | 1.1 – 1.3 times on the two files with large tables, about 1.1 on the retail file, whose table is small (**run**) | A cell may ask for a string not yet read, so it must wait. The spike's first version deadlocked here with several tokenizers (**run**) |
| **Blocks of rows tokenized side by side** | SheetReader (**read**) | A further 2 to 3.5 times (**run**) | Cut after `</row>`, give the cells back in order. A row without its number has to be counted across blocks. The cut text could in principle sit in a comment or CDATA, so a file with either should take the single path. The spike relies on Excel's row numbers |

SheetReader's own paper found that beyond two parsing threads the inflate is the limit ([preprint](https://arxiv.org/abs/2202.13189), sections 5.3 and 5.4, **read**). With the faster inflate the same shows here: four goroutines were only 1.2 to 1.3 times as fast as two on the generated files (**run**).

### What does not carry over

- **SIMD tokenizing.** quick-xml gets its SIMD through `memchr` (**read**). In Go the same thing is `bytes.IndexByte`, already in assembly in the standard library and already used by the rough reader for text. Within a tag the distances are a few bytes, and a plain loop does as well. Anything more would be assembly of scoot's own. **Judged.**
- **Inflating one stream in parallel.** A deflate block may refer to the 32 kB before it. rapidgzip does it by guessing block starts and resolving the references later, and reached 8.7 GB/s on 128 cores ([paper](https://arxiv.org/abs/2308.08955), **read**). No Go library was found that does it. SheetReader's authors gained 35 per cent only by recompressing the files, which scoot cannot ask of a sender (**read**). With klauspost's inflate at under a second for 309 MB of XML, it is not worth it. **Judged.**
- **Shared strings read only as far as a cell asks** (Sylvan, and dhatim's fastexcel-reader; **read**). It gives a first row sooner, but holds two streams open, and a table damaged after the last string used is never noticed. scoot reads the whole sheet anyway. **Judged.**
- **Shared strings on disk.** excel-streaming-reader offers a temp file for them, off by default (**read**). It is for tables that do not fit in memory. Excel's table can be no larger than the zip part says, which is known before reading; a limit with a clear error is simpler. **Judged.**
- **Loading the sheet whole into a tree** (OpenXLSX with pugixml, readxl with RapidXML; **read**) or into a string split by regular expressions (SheetJS, **read**). Their memory is a multiple of the XML: SheetReader's paper measured readxl at 29.5 GB for 600,000 rows by 100 columns (**read**).

## The readers

All **read** from source at the commits given, unless marked.

| Reader | Commit | XML | Inflate | Shared strings | Numbers |
|---|---|---|---|---|---|
| calamine (Rust), which python-calamine and ToucanToco's fastexcel use | `9022e35` | quick-xml, a pull parser over a buffer | `zlib-rs`, streamed, same thread | `Vec<String>` read whole at open | `fast-float2` to `f64` |
| Sylvan.Data.Excel (C#) | `d32fb74` | .NET's `XmlReader` with checks off and a small name table | .NET's `ZipArchive`, same thread | An array filled on demand | Kept as characters, converted when asked |
| SheetReader (C++) | `1e76985` | Its own, byte by byte, only the tags it wants | miniz, on its own thread | A vector, filled on a second thread | `fast_double_parser` |
| DuckDB `excel` (C++) | `253b166` | expat, in 8 kB pieces, paused at each 2,048 rows | minizip-ng, same thread | Arena, with repeats stored once | Text first, then DuckDB's cast |
| libxlsxio (C) | `b0aaef0` | expat, in 256-byte pieces | libzip or minizip, same thread | An array of C strings, grown by one at a time | Left as text |
| OpenXLSX (C++) | `c1220f3` | pugixml, the whole part as a tree | zippy on miniz, whole part | A deque of strings, beside the tree | Converted on reading a cell |
| fastexcel-reader (Java, dhatim) | `d9bf9fa` | Aalto, a StAX pull parser | Apache commons-compress, streamed | A list filled on demand | `BigDecimal`, so no rounding |
| SheetJS 0.20.3 (JavaScript) | the published package | Regular expressions and string splits over the whole part | Its own, whole part | An array of objects | `parseFloat` |
| readxl (R, C++) | `dec72cd` | RapidXML, the whole part as a tree | whole part | A vector of strings | To a double |

No reader inflates or parses several sheets at once by itself, and none but SheetReader uses a second thread (**read**, by looking for threads in each).

### Cut or damaged sheets

| Reader | A sheet cut after a whole row | Known by |
|---|---|---|
| calamine, python-calamine, fastexcel (Python) | An error: the end came before `</sheetData>` | **Run** |
| The rough reader and its faster versions | An error | **Run** |
| **SheetReader** | **Half the cells, and success reported.** On the retail workbook, uncut, it printed a warning about one cell it could not parse, stopped after 12,000 to 15,000 of 4.2 million cells, and still reported success | **Run** |
| **SheetJS** | **An empty sheet, no error**: its pattern wants `</sheetData>` and finds none | **Run**, and **read** |
| DuckDB `excel` | An error from expat, which is told where the part ends | **Read** |
| libxlsxio | expat's error stops the read, but the function that reads whole parts, such as the shared strings, returns 0 whatever happened. Whether a caller learns of a cut sheet was not established | **Read** |
| Sylvan | An error is expected, since .NET's `XmlReader` refuses an unclosed document | **Judged** |

calamine turns a shared string index it cannot parse into string 0 (`unwrap_or(0)` in `read_v`, **read**), a silent wrong value scoot should not copy.

### Text

| | Rich runs joined, phonetic text left out | `_x000D_` decoded | Strict Open XML | Inline strings |
|---|---|---|---|---|
| calamine | yes | yes, with surrogate pairs | yes: matches the end of the relationship type | yes; ignores a stray `<v>` beside one |
| Sylvan | yes | yes, by one 16-bit unit at a time | yes: lists both sets of names | yes |
| SheetReader | joined in shared strings, but phonetic text is joined in too | no | yes: matches the end of the relationship type | yes, but only the last run of a rich one |
| DuckDB | yes | no code for it found | not established | yes |
| libxlsxio | yes | no code for it found | no: compares the whole ordinary name | not established |
| fastexcel-reader | yes | no code for it found | not established | yes, but phonetic text is joined in |
| SheetJS | yes | yes | not established | yes |
| OpenXLSX | yes, one `<t>` a run | no code for it found | falls back to the end of the type | not established |

All **read**. For scoot: calamine's `unescape_xml` is the one to follow. It decodes `_xHHHH_` after the XML entities, joins a surrogate pair written as two escapes, and first looks for `_x` so that ordinary text costs one search. calamine and Sylvan also trim a `<t>` that lacks `xml:space="preserve"`; excelize's behaviour there was not compared. Matching the end of the relationship type (`…/worksheet`) is the simplest way to take strict files.

### Limits against a hostile file

| Limit | Who has it (**read**) |
|---|---|
| A part may not inflate by more than 100 times, past the first 100 kB; no part over 4 GB; no more than 1,000 parts | Apache POI's `ZipSecureFile` and `ZipArchiveThresholdInputStream` |
| `uniqueCount` is a hint only, capped at 8,192 for the first allocation | calamine; Sylvan caps it at 128. DuckDB and SheetReader reserve whatever it says |
| Row and column refused past 1,048,576 and 16,384 as soon as they are read | calamine; Sylvan ignores the columns past it |
| A cell's text refused past 65,534 bytes (twice Excel's 32,767 characters) | DuckDB; SheetReader fails past 32 kB |
| Recorded dimensions not trusted | calamine reserves from them only below 100,000 cells; its limit of 100 million cells is for its dense grid. SheetReader's paper sizes its memory from them |
| No DTD, no outside entities | fastexcel-reader turns both off. calamine resolves the five named entities and character numbers, and refuses any other |

Two things for scoot:

- **`archive/zip` does half the zip bomb work.** It stops a part that inflates past the size its header declares (`checksumReader`, **read**; seen to fail, **run**). So the declared size is a true upper bound, and one check of it before opening a part is a sound limit. 64 MB of spaces made a workbook of 65 kB (**run**), so the size of the file says nothing. The retail sheet inflated 8 times and the generated parts 5 to 7, far from POI's 100.
- **An arena's memory is about the shared string part's declared size** plus 4 bytes a string, so the same check bounds the memory. **Judged.** A cell may still point at one huge string many times, as the real files research saw; the reader itself does not copy it, but what it feeds will.

## Faults found in the rough reader

From `hostile_test.go`, on made-up workbooks of a few cells. **Run.** The faster version in the spike avoids all of them.

| What | Loud or silent | Fix |
|---|---|---|
| `<si/>`, an empty entry that closes itself, is not counted, so **every later string shifts by one** and cells get their neighbour's text | **silent**, unless an index falls off the end | Add an empty string |
| The shared string table is cut short between entries | **silent** if no cell uses a lost string | Require `</sst>`, as `</sheetData>` already is |
| `uniqueCount="-1"` or a huge one | a panic, or a huge allocation | Treat it as a hint and cap it |
| A cell reference of 40 letters | **silent**: a negative column | Refuse past `XFD` |

A comment in the sheet needs care in a window tokenizer: the spike's first version took a cell written inside a comment for a real one (**run**). The rough reader gets this right.

## Published rankings

- **.NET** ([MarkPflug/Benchmarks](https://github.com/MarkPflug/Benchmarks/blob/cda31f7/docs/ExcelReaderBenchmarks.md), by Sylvan's author): Sylvan 162 ms for 65,000 rows, where only unzipping and walking the XML took 112 ms; ExcelDataReader 383, EPPlus 699, ClosedXML 1,072, NPOI 1,571. **Read.** Its file is in the repository, so the readers here were run on it: 917,504 cells took the rough reader 0.75 to 1.0 s, calamine 0.78 to 0.94 s, and the rough reader with the cheap changes 0.32 to 0.37 s (**run**). Sylvan's 162 ms was on its author's machine, which the page does not describe, so how much of the factor of two is the reader is not known. **It is the one sign that a single core may have more to give.**
- **calamine's README**: 1.1 million cells a second against excelize's 0.6 million, on 28 million cells, for versions 0.22.1 and 2.8.0. **Read.** The figure for calamine is close to the runs here.
- **SheetReader's paper**: 2 to 3 times faster than readxl, the fastest R reader it found. **Read.** Here, with 2 parsing threads and the strings beside them, it read 1.3 to 1.5 million cells a second on the generated files, in 220 to 287 MB (**run**).
- **OpenXLSX's README**: 2 to 5 million cells a second, which it now calls "severely outdated". **Read.**

No benchmark was found that ranks readers across languages.

## What this says to the build

**Judged**, from all of the above:

1. Build the reader on a sliding window and an arena from the start. They shape every function, so they are cheap now and dear later.
2. Take klauspost's inflate, moving the module to v1.21.0 or later. Go's own remains a one-line fallback.
3. Leave the goroutines out at first, but keep the tokenizer a function from a window to cells, as in the spike, so that feeding it blocks of rows stays possible.
4. A speed floor of 1 million cells a second on this machine is safe for one core; about 2 million was seen before parsing numbers and writing rows. The machine's noise is up to a third, so a floor in a test needs room.

## Not established

- **Sylvan.Data.Excel, OpenXLSX, libxlsxio, DuckDB's extension and fastexcel-reader were not run.** There is no .NET here. Their behaviour is from source.
- **The speed with the rest of the reader's work in it**: numbers, dates, styles, merges, rows handed to DuckDB.
- **Workbooks with a very large table of strings**, several hundred MB. The arena was tried on 53 MB.
- **Real files beyond the retail workbook.** The spike's faster reader was not put through the 386 test files of the real files research. It handles neither CDATA nor a DOCTYPE (it says so) nor UTF-16.
- **arm64 and Windows.** Everything ran on linux/amd64.
- **The new klauspost inflate's record.** It was 13 days old when measured.
- **How much each part of the "sliding window" row is worth alone.** The window, the arena and the missing copies were changed together.

## Reproducing

```sh
cd spikes/fast-xlsx-readers
go build -o /tmp/spike .
/tmp/spike gen -rows 300000 -cols 30 -unique-text 3 -out r300000.xlsx
/tmp/spike gen -rows 1000000 -cols 5 -unique-text 1 -out narrow1m.xlsx
/tmp/spike read -how tok r300000.xlsx                 # the rough reader
/tmp/spike read -how win+kp r300000.xlsx              # any of +kp +ahead +sst +parse +w2 after "win"
/tmp/spike read -hash -how win+kp+sst+w4 r300000.xlsx # a hash of every cell, to compare variants
/tmp/spike read -sheet "Online Retail" -how win+kp retail.xlsx
/tmp/spike inflate r300000.xlsx                       # Go's inflate against klauspost's
/tmp/spike float
go test -v .                                          # the hostile and cut workbooks
```

`fast.go` is the faster reader, with a switch for each technique. `own.go`, `tok.go` and `rawxlsx.go` are the files of the reader speed research, unchanged. `other/` has the small programs that ran calamine, SheetReader and SheetJS. The retail workbook is the UCI file listed in the real files research. The spike has its own `go.mod`; scoot's is not touched. The branch is never merged.
