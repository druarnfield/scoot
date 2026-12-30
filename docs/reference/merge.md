# Merge

For the person who writes a project's files: what a merge matches rows by, what stops it, what it does not do, and how it keeps the newest row of a key.

| Key | Described |
|---|---|
| `key` | [Merge by key](#merge-by-key) |
| `duplicate_keys` | [Keep the newest row of a key](#keep-the-newest-row-of-a-key) |
| `watermark`, `overlap` | [A watermark and its overlap](watermark.md) |

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## Merge by key

```yaml
# part of a pipeline file
strategy: merge
key: [order_id, line]
```

The **key** is the columns that identify one row. Each is a column of the extract, matched ignoring case, and does not land as a `max` type. Without a [watermark](watermark.md#read-on-from-a-watermark) a merge reads all that the source or the query returns, so it suits a source that keeps only its recent rows, or a query that limits itself. It works for a `table`, a `query` and a `query_file` of every source kind. [When it is worth it over `full`, and which indexes to have](../explanation/choosing-a-strategy.md#when-merge-is-worth-it-and-which-indexes-to-have).

Each of these fails the pipeline run with the target untouched, on a first run too:

- **A NULL in a key column.** It is found before any row is sent.
- **One key on two rows of the extract.** Scoot never picks one of them for you, unless you ask for [the newest](#keep-the-newest-row-of-a-key). It is found on the server, because the target decides which keys are equal: `a1` and `A1` are one key in a database whose collation ignores case, and so are two that differ only by spaces at the end. The error shows up to five of the keys.

**A key that is equal only by the target's collation stops the run too.** The target holds a row with the key `a1`, and the extract brings `A1`. In a database whose collation ignores case these are one key, so the merge would replace the first row by the second, although they may be two different rows. Scoot changes nothing instead, and the error shows up to five of the keys, each beside the one it would replace.

- **Any difference counts:** case, accents, width, and spaces at the end, which SQL Server ignores under every collation. The two values are compared exactly as the target's column stores them. For the same reason a `varbinary` key that differs only by zero bytes at the end stops the run, and so does a `float` or `real` key that is zero with another sign.
- **Where the source holds both keys,** they are two rows. Tell them apart in the query, or add a column to the key that does.
- **Where the source only writes the key in another way now,** for instance because it began to pad its codes with spaces, run once with [`--reread`](reread.md). It reads every row of the source, so if the source holds both keys the run fails on them. If it does not fail, the row the target holds is replaced, with a warning that shows up to five such keys. It works on a `protected` pipeline and on a merge with no watermark.
- **The risk of that reread:** a source that has purged `a1` and now holds another row `A1` looks the same as one that writes `a1` in another way. Then `a1` is lost. The same holds for a query that leaves `a1` out. Look at the keys the error shows before you run it.
- **No other run replaces such a key,** not even one that reads every row for a reason of its own, such as a new column.
- **Where the target's collation tells the keys apart,** they are two rows in the target, and nothing stops. A `table` pipeline carries the collation of a `char` or `varchar` source column to the target; every other text column has the database's default.

**Leave the collation of a key or grouping column as scoot made it.** SQL Server does not compare two columns with different collations. If an `nchar` or `nvarchar` key column of the target, or a grouping column of `group_replace`, no longer has the default collation of its database, `plan` and `run` stop with `collation_changed` before a row is read. The message [says how to put it right](../how-to/repair-a-collation-changed-by-hand.md). `--full-refresh` is no way out here, because it normally keeps the table.

What a merge does not do:

- **A row deleted at the source stays** in the target, and so **the old row of a key changed at the source stays** beside the new one. Only a full refresh takes them out, and it also takes out every row the source no longer has. A run with [`--sweep`](sweep.md) counts them.
- **The same key on two rows in two different extracts is not seen:** the later row wins, and nothing says so. A key that does not really identify one row at the source loses rows in this way.
- **A key column that arrives coarser than it is at the source** can make one key of two. An override does that (`datetime2(0)` over a time with fractions of a second), and so can the read itself (a `TIMESTAMP(9)` is cut to microseconds). In one extract the run fails; in two, the later row wins.

## Keep the newest row of a key

```yaml
# part of a pipeline file
strategy: merge
key: [order_id, line]
watermark: changed_at
duplicate_keys: newest
```

For a source that keeps every version of a row. Where one extract holds a key more than once, the row with the greatest watermark is loaded and the older ones are left out. `duplicate_keys: fail` is the default. You can change from one to the other at any time, with no full refresh.

- **A tie fails the run,** with the target untouched: two rows of a key that share the greatest value. Scoot does not pick one, because the result would depend on the order of the rows. A tie between older versions does not matter.
- **A NULL in the watermark column fails the run too,** before any row is sent, and the error says how many rows have one. Such a row has no age, and it is read on every run: read alone, it would replace a newer row. Under `fail` it is loaded.
- **A key written in two ways fails the run too,** with the target untouched: one extract holds `a1` and `A1`, and the target's collation calls them equal. Scoot does not take them for versions of one row, because they may be two rows and the older one would be lost. It is [the rule above](#merge-by-key) within one extract, so any difference counts, and it holds whichever of the two is newer and whichever the target holds, on a first run, a full refresh and a reread as on any other. The error shows up to five of the keys, each in both ways. Where the target's collation tells them apart, they are two keys and nothing stops.
- **A source whose history holds a key in two ways,** for instance because its codes were once typed in lower case, needs a query that writes it in one, such as `UPPER(order_code) AS order_code`. Where they really are two rows, add a column to the key that tells them apart.
- A plain `--reread` is no way out: it reads both again.
- **The source's value counts,** and not an override of the column.
- A read cuts a date and time to microseconds, so two versions closer than that tie.
- **The run extracts more rows than it inserts.** The change summary has both counts, and the closing line says how many rows were left out.
- **A date more than a day ahead fails the run too,** by scoot's clock in UTC, the same limit as [a watermark's](watermark.md#read-on-from-a-watermark). Such a row would be the newest of its key on every run, and the real changes to that key would be left out. The run fails, with the target untouched, until the row is corrected at the source, so **one such row stops the pipeline**. The error says how many rows there are and shows up to five of their dates.
- A number or a `rowversion` has no such limit, and under `fail` the row is loaded.

**Under a [sweep](sweep.md)** the rules are the same, held for every version the source has and not for one extract:

- **Only the newest row of each key is compared with the target.** An older version at the source is no difference, so a sweep of a source that keeps every version finds nothing where the target holds the newest of each. The closing line counts the rows compared, which is one for each key.
- **No older version is loaded.** A range that is read again may hold an old version of a key whose newest row lies outside it. That version is left out before the merge, so it never replaces the newer row the target holds. The closing line counts it with the rows left out because the target already holds them.
- **The newest is told by the source's value** there too: under an override that rounds two versions to one value, the later one is still the newest, and no tie.
- **A sweep can fail where every ordinary run succeeds,** because it sees all the versions at once. Two rows that tie for the newest of a key, both older than any ordinary run reads again, fail it, and so does a key that the source's history holds in two ways, `a1` years ago and `A1` since. Each fails with `check_failed`, with the target and the watermark as they were, and the error says that the runs before may never have seen the rows together. The next ordinary run loads on. The way out is the one above: tell the rows apart in the query or with one more key column, or write the key in one way.
- **A NULL or a date far ahead in the watermark column fails a sweep as it fails any run.** Every run reads such a row, so the pipeline was failing already.
- **Where the key holds the watermark column,** each version is a row of its own in the target, and a sweep finds a version the target lacks as it finds any missing row.
