# What the target looks like

For the person who writes a project's files: the columns, the types and the index of the table a pipeline loads.

| Key | Described |
|---|---|
| `columns` | [Column overrides](#column-overrides) |
| `clustered_index` | [The clustered index](#the-clustered-index) |

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

Target columns take the extract's names and order exactly, and every column is nullable unless an override says otherwise: `NOT NULL` is never copied from the source. Two extract columns that differ only by case, or a name over 128 characters, is an error. A column named in `columns`, `group_by`, `key` or `clustered_index` matches the extract's column ignoring case.

## Column overrides

```yaml
# part of a pipeline file
columns:
  ACCOUNT_ID: {type: int, nullable: false}
  NOTES:      {type: nvarchar(max)}
```

A **column override** gives a type, a nullability, or both. List only the columns you change. The type is a SQL Server type written as in T-SQL, from a fixed list of the types scoot can write; `validate` refuses others. `datetimeoffset`, `datetime2(7)` and bare `datetime2` are not on it (use `datetime2(6)`); `time(7)` is. Scoot converts the extract to the declared type, and a narrower scale or precision rounds. `columns` does not rename, and naming a column the extract lacks is an error.

An overridden `char` or `varchar` takes the target database's default collation, and an override cannot state a collation. To keep a source column's collation, leave it un-overridden on a `table` pipeline. Where the database's default code page is multi-byte (932, 936, 949, 950 or 65001), a `char`/`varchar` override is refused: declare `nchar`/`nvarchar`.

## The clustered index

Nothing is inferred from the source: **a target is a heap unless the pipeline declares `clustered_index`**. It is an ordered list of extract columns, ascending, non-unique, rowstore. There are no primary keys, nonclustered indexes or columnstore. It is refused when a listed column is missing from the extract, is a `max` type, or the key would exceed 900 bytes. Under `full` the index is built on the load table before the swap; under append, group replace and merge the rows are inserted into the existing index. An index added to a managed target by hand does not survive a rebuild. [Which one suits a merge](../explanation/choosing-a-strategy.md#when-merge-is-worth-it-and-which-indexes-to-have).
