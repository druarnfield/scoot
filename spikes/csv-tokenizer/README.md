# Spike: a CSV tokenizer in Go that reads one file on several cores (#431)

A spike for ticket #431, on a branch that is never merged. It asks whether scoot should read CSV with a tokenizer of its own in place of DuckDB's `read_csv` (ADR 0025), and what the hand-back to DuckDB (ADR 0015) then costs. Nothing in the product is changed: `internal/conversion`, `internal/tablefunc` and `internal/fileread` are used as they are.

## What is here

| File | What it is |
|---|---|
| `tokenizer.go` | The tokenizer of the tracer's one dialect, and the two functions that find where a range of the file starts among its quotes |
| `read.go` | `Read.Into`: the file cut into ranges, each read, tokenized and converted on a goroutine of its own, the batches handed to `tablefunc.RunFilled` in file order |
| `direct.go` | `Read.IntoDirect`, a trial: the same, but each goroutine writes its rows into a DuckDB chunk itself, and one table function points its output at them, in file order |
| `unordered.go` | `Read.IntoUnordered`, a trial: a table function DuckDB calls on several threads, each reading a range; the rows land in no order |
| `awkward_test.go` | 39 awkward files, a random file and the numbering of records, each read beside the current read (DuckDB's reader) with ranges of 1 byte to 4 MiB |
| `measure_test.go` | The measurement, run only when asked for |
| `read402/` | The measurement of #402's read and of its scan alone, kept as text: they are tests of that branch's package |

## How it works

- **A file is cut into ranges of 4 MiB.** A record belongs to the range its first byte is in, and the goroutine that reads a range reads past its end to finish its last record.
- **Where a range starts among the quotes is found before any is tokenized.** Every range is followed from each of the three states it may start in (outside quotes, inside a quoted value, just after a quote inside one), all ranges at once. Then the ranges are gone through in order, each one's start picking which of its three ends is the next one's start. It follows quotes only, a search at a time, and took 0.05 s for 671 MiB.
- **Counting quotes is not enough,** which was the first thing tried. DuckDB takes a quote in the middle of an unquoted value as a character (`5" nail`), so an odd count does not mean a value is open.
- **A record's number is the records of every range before its own, plus its place in its range.** Each range counts its own records. The one goroutine that takes the ranges in order adds them up, and renumbers what did not fit as it goes. A malformed record is numbered the same way. Nothing rests on the order DuckDB reads in: the unordered trial reports the same record numbers.
- **The first error in file order is the one reported,** whatever range found one first.

## The figures

On a GitHub runner (`ubuntu-24.04`, 4 cores), run 52118674155, three rounds with every reader in turn. One generated file, the one #430 measured: 3,000,000 rows by 20 columns, 671 MiB. Load average 1.9 to 4.6 throughout.

| Reader | Round 1 | Round 2 | Round 3 | Ratio to DuckDB's typed read |
|---|---|---|---|---|
| DuckDB's own typed read | 2.00 s | 1.98 s | 1.98 s | 1 |
| The read as #430 left it | 6.38 s | 5.47 s | 5.48 s | 2.8 to 3.2 |
| The read of #402 (DuckDB's read with scoot's scan beside it) | 6.95 s | 6.12 s | 6.17 s | 3.1 to 3.2 |
| **The spike, handed back by `tablefunc` as it is** | 3.95 s | 3.91 s | 3.88 s | **2.0** |
| **The spike, chunks written directly, file order kept** | 2.06 s | 2.07 s | 2.01 s | **1.0** |
| The spike, in no order, on DuckDB's threads | 3.20 s | 3.22 s | 3.05 s | 1.5 to 1.6 |

A second run, 52119773046, on a faster runner, agreed on every ratio: DuckDB 1.41 to 1.44 s, the read of #430 4.17 to 4.53 s (3.0 to 3.2), the read of #402 4.66 to 5.24 s (3.3 to 3.6), the spike 3.01 to 3.06 s (2.1), chunks written directly 1.50 to 1.60 s (1.1), in no order 2.28 to 2.40 s (1.6 to 1.7).

The parts, first run:

| Part | Time |
|---|---|
| Tokenized and converted, nothing handed back | 1.66 to 1.72 s |
| The hand-back alone: `tablefunc` landing the same batches, already converted | 3.11 to 3.14 s |
| Finding where the ranges start | 0.05 s |
| #402's scan alone, one goroutine | 1.93 s |

Every table was the same as the current read's by count and by a checksum of every row's content and place, on every round. The unordered table had the same rows in another order.

The dev machine's own figures were thrown away: its load average was 11 to 56 and one reader took 9 s and 46 s in the same sitting.

## What the time is spent on

- **With `tablefunc` as it is, the hand-back is the limit.** It is one thread, and took 3.1 s alone where the tokenizer and the conversion took 1.7 s on four cores. Of its 3.06 s of CPU, 2.24 s was Go writing values into DuckDB's vectors a call at a time (text 0.81 s, the 28-digit decimal through `big.Int` 0.47 s), and about 0.8 s DuckDB's own casts and insert.
- **Written directly, the one thread copies nothing.** In 2.06 s of wall time and 7.6 s of CPU: the conversion 3.5 s, the tokenizer 0.8 s, writing the chunks 1.1 s (0.9 s of it the calls that copy long text), all across the cores; and DuckDB's statement 1.2 s on its one thread.
- **The tokenizer itself is about a tenth of the work.**

## Where it differs from DuckDB

Of 39 awkward files, 37 read the same, or both reads fail: quoted line breaks, quoted delimiters, doubled quotes, empty and quoted-empty values, a last record with no line end, `\r\n`, a byte-order mark, blank lines, too few and too many fields, an unterminated quote, mixed line ends, a byte that is not UTF-8. Two differ:

| File | DuckDB | The spike |
|---|---|---|
| A space before an opening quote: `1, "x",y` | The value is `x` | The value is ` "x"`, quotes and all |
| A space after a closing quote: `1,"x" ,y` | The value is `x` | The record is refused |

#402's scan follows DuckDB on both. A tokenizer that did too would look back over spaces where it now looks at the one byte before a quote.

## Running it

```
go test ./spikes/csv-tokenizer
SCOOT_SCRATCH_DIR=<a folder outside the repo> SCOOT_SCRATCH_ROWS=3000000 SCOOT_SCRATCH_LANDINGS=1 \
  go test -run 'TestMeasure$' -v -timeout 30m ./spikes/csv-tokenizer
```

A push to this branch runs the measurement on a runner (`.github/workflows/csv-tokenizer-spike.yml`), with #402's read beside it.

## What the spike leaves out

- Every `csv` key but the defaults, compressed files and encodings other than UTF-8. #402's scan has them all.
- A limit on a record's size: an unterminated quote reads the rest of the file into memory.
- More than one file to a read, `file_finished`, and the wording of `fileread`'s errors.
- `IntoDirect` reaches DuckDB's chunk through the driver's first field, which the driver does not offer, and gives DuckDB's memory back only on the paths the tests take.
