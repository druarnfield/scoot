# Code page fit

**Question.** How does the check before writing test, in DuckDB, that every character of a staged Unicode string can be held by a `char` or `varchar` target column's code page? ([Spike: test whether a character fits a varchar column's code page](https://github.com/druarnfield/scoot/issues/52))

[How SQL Server non-Unicode strings are read](https://github.com/druarnfield/scoot/issues/49) decided that the check fails on any such character, because SQL Server replaces it silently. The case arises when a column override declares `char` or `varchar` for a Unicode extract column. DuckDB has no encoder for Windows code pages.

Setup: DuckDB 2.0.1, `mssql` v0.3.0, SQL Server 2019 (15.0.4520.7), database default collation `SQL_Latin1_General_CP1_CI_AS`. Run on 2026-12-18 against the dev server over loopback, on a shared machine with 16 cores. Everything below was run unless marked. Full output is in [`out/probe.md`](out/probe.md).

## Answer

Ask the server which characters the code page holds, and build a regular expression from the answer.

1. **One query gives the exact set.** For every code point U+0000–U+FFFF, the server casts `NCHAR(i)` to `varchar` in the column's collation and back, and returns the ones that come back unchanged. It took 250–470 ms for each of 18 collations across 17 code pages.
2. **The set is what the write path does.** Every code point U+0001–U+FFFF was written through the extension's bulk `INSERT` into a `varchar` column of each collation. The code points that landed unchanged were exactly the set from step 1, for all 18 collations. No write raised an error.
3. **A character class built from the set is exact in DuckDB.** `regexp_matches(col, '[^…]')`, listing every range that fits, flagged exactly the misfits when tested one code point at a time, for all 18 collations. It also flags a character above U+FFFF.
4. **It is cheap.** On 10,000,000 rows of about 40 characters it took 0.2–0.5 s. The same query returns an offending value for the error message.

## What the write path does to a misfit

Nothing is refused. Of 63,487 code points written to a code page 1252 column, 255 landed unchanged, 62,791 became `?` and 441 became a different character: `Ω` → `O`, `Ā` → `A`, fullwidth `Ａ` → `A`, and in code page 850 `–` → `-`. The lookalikes are the dangerous ones, because the value still looks plausible.

## Why not a table built into scoot

Python's codecs stood in for a built-in table. For 12 of 17 code pages they disagree with the server.

| Code page | Server holds | Python codec holds |
|---|---|---|
| 1252 | 256 | 251 |
| 1253 (Greek) | 256 | 239 |
| 874 (Thai) | 256 | 225 |
| 936 (Simplified Chinese) | 24,070 | 21,919 |
| 950 (Traditional Chinese) | 19,840 | 13,870, including some the server does not hold |

- The server gives every byte of a single-byte code page a character, mapping unassigned bytes to C1 controls. The codecs leave them undefined.
- For code page 950 the codec accepts characters the server changes, so a built-in table could pass a value the server then alters.
- Go's `golang.org/x/text` tables were not run. Go was not installed on the machine.

Asking the server needs no table, cannot drift from the server, and covers any collation.

## Double-byte and UTF-8

- **Double-byte code pages work the same way.** Japanese (932), Simplified Chinese (936), Korean (949) and Traditional Chinese (950) hold 9,402 to 24,070 code points. Their patterns are up to 53,000 characters long and were still exact, at 0.2–0.5 s on 10,000,000 rows.
- **A `_UTF8` collation holds everything**, including characters above U+FFFF. No test is needed there.
- **No other code page holds any character above U+FFFF.** Only one such character was tried, U+1F600.

## Length is a separate matter

A `varchar(n)` bound is in bytes. The step 1 query also returns each character's byte length:

| Code page | Bytes for one character |
|---|---|
| Single-byte | 1 |
| Double-byte | 1 or 2 |
| UTF-8 | 1 to 3 in the BMP |

So in a double-byte or UTF-8 column, counting characters is not enough for the length check. Counting bytes in DuckDB was not run.

## Cost

10,000,000 rows, three columns of about 40 characters, in-memory DuckDB, best of three.

| Query | Time |
|---|---|
| `max(length(col))`, for comparison | 0.02–0.04 s |
| Code page 1252 class over ASCII or Latin text | 0.26–0.27 s |
| Code page 932 class over Japanese text | 0.31–0.47 s |
| An ASCII pre-filter before the class | 0.39–0.55 s (slower, not worth having) |

## Not tested

- U+0000 through the write path. The server's cast holds it; a DuckDB string was not tried with it.
- The statement path for loads of 1,000 rows or fewer. The earlier round-trip spike saw the same replacement there.
- Characters above U+FFFF beyond one example.
- A column longer than about 40 characters, or `varchar(max)`.
- SQL Server 2016 and 2017. They are only ever sources, so no override column lands there.

## Running it

`./run.sh` needs `uv` and the environment variables listed at the top of [`common.py`](common.py). It takes about two minutes. It creates and drops `cpf_*` tables in the SQL Server `scoot_spike` schema and rewrites `out/`.

## Verdict

**works**

Scoot reads the target database's default collation, asks the server once which code points its code page holds, and tests each overridden `char` or `varchar` column with one regular expression in the check before writing. The set matched the bulk write path exactly for every code page tried, single-byte and double-byte, so no `char` or `varchar` override needs refusing on account of its code page. A column in a `_UTF8` collation needs no test.
