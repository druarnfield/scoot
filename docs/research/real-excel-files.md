# Which openly licensed workbooks saved by Excel can scoot test against, and do the readers agree on them?

Research for issue #353, on map #333. Written 27 December 2026. It builds on the excelize research (`docs/research/excelize-limits.md` on branch `research/excelize-limits`) and the reader speed research (`docs/research/xlsx-reader-speed.md` on branch `research/xlsx-reader-speed`), and does not repeat them.

Every claim says how it is known:

- **Run**: observed with the throwaway spike in `spikes/real-excel-files/` on this branch.
- **Read**: taken from source code, a licence page or a dataset's record, and not run.

Versions: excelize v2.11.1, Go 1.27.5, Python 3.12, linux/amd64. "The rough readers" are `own-xml` (`encoding/xml`) and `own-tok` (a hand-written tokenizer) from the reader speed research, copied unchanged.

## The answer in short

- **There are enough good files.** 13 statistical and research releases and 31 small feature files are listed with their URLs and checksums in `spikes/real-excel-files/files.tsv`. All 13 releases say Excel wrote them. They should be **fetched at test time, not committed**. **Run** (all 44 fetched and matched).
- **excelize read every cell of every release correctly**, against an independent reading by a third XML parser: 26 releases and 1.96 million cells, then a real workbook of 541,910 rows and 4.2 million cells. No difference and no error. **Run.**
- **The rough readers returned no wrong number.** On those 27 releases `own-xml` differed only in giving an empty text where excelize gives nothing, and `own-tok` also in line endings inside text. **Run.**
- **The rough readers are not ready for files in general.** On 386 test files that name desktop Excel as their writer, `own-xml` was clean on 352, `own-tok` on 210 and excelize on 380. Most of the faults are loud and small; the silent ones are listed below. **Run.**
- **excelize has faults of its own.** It refuses the right password on a workbook encrypted by Excel for Mac, and it drops a cell without an error when an attribute of the cell will not parse. **Run**, with the cause **read** in its source.
- **The gain in speed holds on a real file, for the tokenizer only.** `own-tok` read the 541,910 rows in 3.5 to 3.6 s, against 30 to 35 s for excelize and 22 to 34 s for `own-xml`. **Run**, on a busy machine.

## Sources, licences, and whether a file may be committed

Licences are **read** from the pages named, unless marked.

| Source | Licence | May it be committed? | Use |
|---|---|---|---|
| UK Office for National Statistics | Open Government Licence, with exemptions ([terms](https://www.ons.gov.uk/help/terms-and-conditions)) | Yes, with attribution | Fetch. Old editions keep their own URL (`/current/previous/v103/`) |
| Other UK departments, on GOV.UK | OGL v3.0 "except where otherwise stated" ([terms](https://www.gov.uk/help/terms-conditions)) | Yes, with attribution | Fetch. Each upload has its own URL |
| Australian Bureau of Statistics | CC BY 4.0, except logos, microdata and third-party content ([page](https://www.abs.gov.au/website-privacy-copyright-and-disclaimer), read in the Internet Archive's copy) | Yes, with attribution | Fetch **from the Internet Archive**: the ABS site answered 503 to a plain client (**run**) |
| US Bureau of Labor Statistics | Public domain, except some photographs ([page](https://www.bls.gov/bls/linksite.htm)) | Yes | Fetch from the Internet Archive: the live file is replaced every month |
| US Energy Information Administration | Public domain ([page](https://www.eia.gov/about/copyrights_reuse.php)) | Yes | Fetch |
| US National Center for Education Statistics | Public domain unless stated ([page](https://nces.ed.gov/help/)) | Yes | Fetch |
| US Bureau of Economic Analysis | May be reproduced without permission unless stated ([page](https://www.bea.gov/help/faq/147)) | Yes | Fetch |
| US Census Bureau | A work of the US government. Its [citation page](https://www.census.gov/about/policies/citation.html) asks for citation; no licence statement was found on it | Probably; not confirmed | Fetch |
| UCI, Online Retail | CC BY 4.0 ([record](https://archive.ics.uci.edu/dataset/352/online+retail)) | Yes, with attribution; it is 24 MB | Fetch |
| Apache POI test data | The repository is Apache-2.0. Its `LICENSE` and `NOTICE` say nothing of the test files | Doubtful, file by file: many came with bug reports, and some file names point to other organisations' websites | Fetch, pinned to a commit |
| calamine tests | MIT (`LICENSE-MIT.md`) | Yes, with the notice; some also came with bug reports | Fetch, pinned |
| openpyxl tests | MIT (`LICENCE.rst`) | Yes, with the notice | Fetch, pinned |
| excelize tests | BSD 3-Clause | Yes, with the notice | Fetch, pinned |
| SheetJS `test_files` | Its README, as a web search summarised it, gives Apache-2.0 for root files and other licences for the rest | **No, and do not use.** GitHub's API answers "Repository access blocked", reason `private_information`, since July 2024 (**run**) | None. Mirrors were not looked for |

**Recommendation: fetch everything, commit nothing.** The licences would allow most of it, but:

- Releases carry the names, telephone numbers and email addresses of the statisticians to contact (seen in the housing table). They are public there, and need not be copied into scoot's history.
- The map already says the committed fixtures are generated. A fault found in a real file can be copied into a generated one of a few cells.
- A checksum list turns a file that changes or disappears into a clear failure. Such a test belongs outside the pull-request suite, since it needs the network and the whole set takes about three and a half minutes (**run**), most of it on the retail workbook.

### The three known corpora

| Corpus | Usable? | Why |
|---|---|---|
| Enron | **No** | Spreadsheets taken from the emails of a company's staff, so business and personal data, against the map's privacy rule. The emails predate `.xlsx`, so the files are `.xls`, which is out of scope. The figshare record of the paper (1222882) gives no licence and now holds one PDF, not the spreadsheets |
| EUSES | **No** | Published in 2005, before `.xlsx`. A later paper, quoted in a web search and not opened, says it is not public and is for researchers. The consortium's resources page no longer mentions a corpus |
| FUSE | **No** | [Zenodo](https://zenodo.org/record/581678) gives CC BY 4.0, but over 249,376 files crawled from the web whose owners did not license them. Nobody has checked them for personal data. It is one zip of 9.4 GB. How many are `.xlsx` was not established |

All **read**; no corpus was downloaded.

## The set

`files.tsv` has the exact URL, SHA-256, licence and attribution of each file. "Wrote it" is the `Application` and `AppVersion` in `docProps/app.xml`: 16.03 is Excel 2016 or later, 15.03 Excel 2013, 14.03 Excel 2010, 12 Excel 2007. A program that edits a workbook may leave that name in place, so it is good evidence and not proof.

### Releases

**Run** for the counts; the messes were found by reading the cells of one sheet of each and by counting features across all sheets.

| File | Wrote it | Sheets, cells | Messes of the map it carries |
|---|---|---|---|
| `ons-cpi-detailed` | Excel 16.03 | 57; 248,364 | A link and a warning above the table; two tables on one sheet; a header over several rows with merges; a row of series codes under the header; address and telephone below; 153 rich text strings; broken names |
| `desnz-et-1.1` | Excel 16.03 | 10; 8,383 | 7 **Excel tables**, one with a header `Column1` and with a total row and a per-cent-change row inside its range; years, then months as text (`October 2026 [provisional]`); 4,653 formulas with saved values; a hidden sheet; hidden columns; numbers as text (`-1.0 `) |
| `ho-fire0401` | Excel 16.03 | 12; 162,895 | 3,600 hidden rows and a filter; 5 hidden sheets of working; 115 error cells; plain, shared and array formulas; booleans; 14,203 rows |
| `hmt-pesa-ch5` | Excel 16.03 | 9; 3,305 | Table starting in column B; section headings in the data; years over `outturn`; ten footnotes; 33 error cells; a hidden sheet; 62 of 70 names broken |
| `mhclg-table211` | Excel 16.03 | 1; 1,588 | **A year to fill down** beside quarters; a merged two-row header; empty spacer columns; notes and contacts below |
| `abs-5489-2026` | Excel 16.03 | 13; 319,342 | Four title lines; the same kind of table over several sheets; 88,812 cells holding an empty text; 22,296 rows |
| `abs-anzsco-structure` | Excel 16.03 | 8; 9,160 | 870 merges; codes stored as text; a copyright footer; protected sheets; names that point to other files |
| `eia-hs861m-1990-2009` | Excel 15.03 | 3; 377,995 | A three-row merged header with units; `.` for no value; yearly subtotals (month `.`) among the months; a footnote row; filters |
| `census-nst-est2024-pop` | Excel 16.03 | 1; 415 | A merged two-row header; national and regional totals above the states; `.Alabama`-style labels; notes |
| `nces-203.20` | Excel 16.03 | 1; 1,480 | A two-row header whose merged text is repeated in each cell; a row of column numbers; section headings; leading non-breaking spaces |
| `bea-gdp-vintage` | Excel 16.03 | 2; 7,254 | **A block for each quarter**: a heading, a repeated three-row header, then rows; numbers as text (`31,422.5`); `.....` for no value; notes run into the date cell |
| `bls-cesanatab1` | Excel 14.03 | 1; 884 | Every number stored as text padded with non-breaking spaces; indentation by dots; 177 rich text strings |
| `online-retail` | Excel 15.03 | 1; 4,198,746 | The **design-size** file: 541,910 rows by 8 columns, 24 MB, with date serials. A plain table |

Fourteen more releases were downloaded and read with the same result. They are not in the set because they add no new mess.

### Feature files

| Feature | Files |
|---|---|
| 1904 dates | `poi-48962` (Excel for Mac 2008), `calamine-date_1904` (LibreOffice) |
| Rich text; phonetic runs | `poi-45544`; `poi-51519` |
| Encrypted | `poi-protected_passtika` (password `tika`), `poifs-60320-protected` (`Test001!!`), `poifs-protected_sha512` (`this is a test`) |
| Strict Open XML, and a cell of type date | `poi-SampleSS.strict`, `poi-SimpleStrict` |
| Namespace prefix on every element | `poi-58760` |
| `.xlsm` with macros | `poi-57181` (also names, formulas, chart sheets, a hidden sheet), `calamine-vba` |
| Excel tables; tables used by formulas | `calamine-table-multiple`; `poi-StructuredRefs-lots-with-lookups` |
| 50,000 merges | `poi-57893-many-merges` |
| Array formulas and error cells | `poi-MatrixFormulaEvalTestData` |
| Formulas with no saved value | `excelize-Book1` |
| Chart sheets; hidden sheets; an empty sheet | `poi-WithChartSheet`; `openpyxl-hidden_sheets`; `openpyxl-empty` |
| `_x000D_`-style escapes in text | `calamine-has_x000D_`, `calamine-has_x000D_str`, `calamine-string_bom`, `poi-60289` (Access) |
| Odd packaging | `calamine-renamed_workbook_part`, `calamine-case_insensitive_part_name` |
| Odd cells | `calamine-missing_r_attributes`, `calamine-cell_cdata`, `calamine-inlineStr_with_value`, `calamine-empty_s_attribute`, `poi-bug69769` (Excel Online) |

## How the readers were compared

`compare.py` reads each sheet with Python's `zipfile` and expat, which share no code with excelize or Go's XML parser, and follows the Open XML rules for shared strings, phonetic runs, escapes, and cells with no reference. Each Go reader's cells are compared with that, cell by cell, as stored values. Blank and empty cells are left out on the excelize side, because its iterator returns the same empty string for both.

The comparison ran over the set, and over every `.xlsx` and `.xlsm` in the four test collections, broken and hostile files included.

| Files | Files read by the arbiter | Cells | excelize clean | own-xml clean | own-tok clean |
|---|---|---|---|---|---|
| Releases (without the retail file) | 26 | 1,955,541 | 26 | 20 | 10 |
| Retail file | 1 | 4,198,746 | 1 | 1 | 1 |
| Test files naming desktop Excel as writer | 386 | 916,880 | 380 | 352 | 210 |
| Other test files | 101 | 261,829 | 99 | 90 | 76 |

**Run.** "Clean" means no difference and no error on any sheet. 33 more files could not be opened by the arbiter (encrypted, cut short, or made by a fuzzer). Two did not finish in the time limit. One, with 1,024 sheets, was clean when run alone: the rough readers load the shared strings again for each sheet. The other, `poc-shared-strings`, repeats one string of a million characters in a great many cells: the spike had written 7.5 GB when it was stopped. `results.tsv` has a line for each file of the set, and `wide-disagreements.tsv` one for each of the other test files where any reader differed.

## Where they disagree or fail

### The rough readers

| What | own-xml | own-tok | Loud or silent | Seen in |
|---|---|---|---|---|
| A line break in text stored as CR LF comes back as CR LF. XML says a parser must give LF | right | **wrong** | silent | 794 cells in 16 of 26 releases |
| A cell holding an empty text is given as a value, where excelize gives nothing | differs | differs | silent | 89,619 cells in 6 of 26 releases |
| `_x000D_` and the like are left as written | **wrong** | **wrong** | silent | 5 files (4 naming Excel, 1 Access) |
| `<sheetData/>`, how Excel writes an empty sheet, is reported as a sheet cut short | right | **wrong** | loud | well over 100 files |
| A chart sheet or macro sheet is reported as a sheet cut short | **wrong** | **wrong** | loud | 14 sheets |
| Strict Open XML: "no sheet" | **fails** | **fails** | loud | all 5 strict files, all saved by Excel |
| The workbook part is not at `xl/workbook.xml`, or part names differ in case | **fails** | **fails** | loud | 7 files, mostly from other programs |
| A space after a shared string's index (`<v>2 </v>`) | **fails** | **fails** | loud | a file from Excel Online |
| CDATA | right | **fails** | loud | 2 files, not from Excel |
| An inline string with a stray `<v>` beside it: the two are joined | **wrong** | **wrong** | silent | 1 file |
| Two zip parts of the same name: the first is taken, excelize takes the last | differs | differs | silent | 1 made-up file |

**Run.** Every one looks small to fix; none was fixed here. An empty text is a design choice and not a fault: a reader of scoot's own can tell "empty text" from "blank", excelize's iterator cannot, and scoot would have to say which it means. It matters most for a rule that drops blank rows.

### excelize

| What | Loud or silent | Seen in |
|---|---|---|
| **Refuses the right password** on a workbook encrypted by Excel for Mac 15 | loud, but the message says the password is wrong | `poifs-60320-protected` |
| **Drops a cell whose attributes will not parse**: with `s=""` on every cell, a sheet of 10 values read as empty, with no error | **silent** | `calamine-empty_s_attribute`; also 2 cells with a huge shared formula index |
| Leaves `_x000D_` as written in a formula's saved text, though it decodes it in shared strings | silent | `calamine-has_x000D_str` |
| Will not read a sheet whose name is over 31 characters | loud | 1 file |
| Will not open a workbook from the Excel 2007 beta | loud | 1 file |

**Run.** The causes of the first two, **read** in v2.11.1:

- The password: the file's package uses SHA-1 and its password key uses SHA-512. `convertPasswdToKey` in `crypt.go` hashes the password with `KeyData.HashAlgorithm`, the package's, where the key's own algorithm is wanted. Files that use one algorithm for both are not affected. `msoffcrypto-tool` opened the same file with the same password, and excelize then read all 119 cells of the decrypted copy (**run**).
- The dropped cell: `rowXMLHandler` in `rows.go` discards the error of `cellXMLHandler`, and then that of `getValueFrom`. No file unquestionably saved by Excel was seen to trigger it. The file that did names Excel for Mac, but it is a test made for this fault.

Excel's own encryption otherwise worked: two `standard` files from Excel 2007 and two `agile` files from Excel 2013 and 2016 opened with the right password, gave the same cells as the copy decrypted by `msoffcrypto-tool`, refused a wrong password, and with none gave `zip: not a valid zip file`. These files hold 0 to 5 cells each. **Run.** One of them (`protect.xlsx` in POI, not in the set) uses `VelvetSweatshop`, the default password with which Excel encrypts a workbook that has no password to open; excelize does not try it, so such a file fails with the zip message until scoot passes it. **Run** (the failure and the password), **read** (its meaning, from POI's `Decryptor.DEFAULT_PASSWORD`). The rough readers cannot decrypt.

### Beside the cells

`meta.py` compared what excelize says of a workbook with the arbiter's reading: defined names, the 1904 flag, and each sheet's visibility, merges, and Excel tables with their ranges.

- **All 26 releases agreed**: 2,287 merges, 24 Excel tables, 619 names. **Run.**
- Over the test files, every difference was one of these: chart and macro sheets, where `GetMergeCells` and `GetTables` return an error; invalid files; one ONLYOFFICE table that has no `name`; and one hand-made file where the tables' paths were not followed. **Run.**

So the map's gaps for tables, names, merges, 1904 and `.xlsm` close in excelize's favour on files saved by Excel.

## The design-size file

`online-retail.xlsx`, 541,910 rows and 4,198,746 cells, saved by Excel 2013. Two runs each, one after another, with the programs of the reader speed research. The load average was 15 to 20 on 16 cores, so the times are indicative. **Run.**

| Reader | Wall time | Peak memory | Temp disk |
|---|---|---|---|
| excelize | 29.6 – 34.9 s | 22 – 30 MB | 176 MB |
| own-xml | 21.7 – 33.9 s | 28 – 45 MB | 0 |
| own-tok | 3.5 – 3.6 s | 15 MB | 0 |

`own-tok` was 8 to 10 times excelize's speed, as on the generated files. `own-xml` was much closer to excelize than the 2.6 times measured there; its two runs differ by half, so the noise is large.

## What the real files say about messes

For the declaration, seen in the releases (**run**):

- **Null words vary by publisher**: `.`, `..`, `....`, `.....`, and blank. One file can use two.
- **Numbers as text** come with thousands commas, a trailing space, a leading `+`, and non-breaking spaces, which Go's `strings.TrimSpace` removes and a trim of plain spaces does not.
- **A stored number is not what the reader of the sheet sees**: `106.82999999999998` is stored where the sheet's format rounds it.
- **An Excel table is not always clean data.** One table's range holds a `Total` row and a per-cent-change row, and its first header is `Column1`.
- **Defined names are often broken**: 62 of 70 in one release are `#REF!`, and some point to other files. A named range needs its own clear failure.
- **Hidden rows are common and large**: one sheet hides 3,600. Every reader returns them like any other row.
- **A date is not always a serial.** In a strict workbook a cell can have type `d` and hold `1990-01-01`; excelize gives that text. A declared date column should accept both.
- **The recorded dimensions can be wrong**: on 8 of 886 sheets naming Excel as writer they were smaller than the cells, and 6 had none. None of the readers here uses them.

## Still not covered

- **Drift from month to month.** Nothing was compared across editions. ONS and GOV.UK keep past editions at fixed URLs, so a series could be added.
- **A release that is an `.xlsm`**, or is encrypted. Both appear only as small test files.
- **An encrypted workbook of any size**, and Excel's `extensible` encryption.
- **A formula Excel saved without a value.** One file names Excel for Mac and has 5; how they came about is not known.
- **A messy sheet of design size.** The large file is plain and the messy ones stop at 22,296 rows. Nothing near 100 MB was found.
- **Workbooks from inside a business**, which these sources cannot stand in for.
- **Files from Google Sheets.** None was looked for.
- **Excel opening the same files.** The arbiter follows the standard; nothing was checked against what Excel shows.
- **Health data.** NHS England answered with an empty 202 page and NHS Digital, USDA and the FBI with 403 to a plain client, and were left alone.

## Reproducing

The workbooks are untrusted: keep them outside the repository and never open them in a program that runs macros. `fetch.py` refuses a directory inside a git repository.

```sh
cd spikes/real-excel-files
go build -o /tmp/spike .
python3 -I fetch.py ~/real-excel-files          # 44 files, about 36 MB
python3 -I run.py /tmp/spike ~/real-excel-files # writes results.tsv
python3 -I compare.py /tmp/spike FILE [PASSWORD]   # one file, with samples of each difference
python3 -I meta.py /tmp/spike FILE...              # merges, tables, names, date system
```

The wide comparison ran `compare.py` over sparse clones of `apache/poi` at `6776fd3a`, `tafia/calamine` at `9022e357` and `qax-os/excelize` at `f994a46c`, and openpyxl's test files at `52c77fde`, with a limit of 50 seconds a file. `own.go` and `tok.go` are the files of `spikes/xlsx-reader-speed/`, unchanged. The spike has its own `go.mod`; scoot's names none of this. The branch is never merged.
