# The statement of an SSAS pipeline

For the person who writes a pipeline on an SSAS source: how a DAX or MDX statement is read in chunks, how its columns are named, and what a result with no row does. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

## Chunks

`chunks` is one mapping holding either `values` (a list, with a required `type` of `text`, `integer` or `date`) or a **values statement**, `query` or `query_file`, where `type` is forbidden and comes from the statement's one column. A values statement is always in the pipeline's language, its `query_file` carries the matching extension, and it is tried once, with no retry. The placeholder must be in the statement exactly when `chunks` is. A list holding none, a duplicate or a null fails `validate`; a values statement that returns none, a duplicate or a null fails the pipeline run with `invalid_chunk_values`.

There is one statement per chunk value and no chunk size. Scoot substitutes at the placeholder and rewrites nothing else.

| Placeholder | Type | DAX | MDX |
|---|---|---|---|
| `<<chunk>>` | text | `"..."`, `"` doubled | the same |
| `<<chunk>>` | integer | its digits | the same |
| `<<chunk>>` | date | `DATE(y,m,d)` | `CDate("yyyy-mm-dd")` |
| `<<chunk:raw>>` | any | the value's text, `]` doubled, for use inside a member key `&[...]` | the same |

Tested in part: [what is tested](what-is-tested.md#a-date-at-chunk). Write `<<chunk:raw>>` only inside a member key `&[...]`: the one character it doubles is `]`, so anywhere else a value can end the literal around it, and with a values statement the values are whatever the server returns.

The first chunk value's schema block fixes the extract table's columns, and `plan` reads the same chunk's. A later chunk may declare another type for a column only if it holds no value in it (SSAS types an all-blank column `xsd:long`); any other disagreement fails the extract, naming the column and both types. A first chunk that is blank in a column types it `bigint`, and a later chunk with values in it fails: override the column, or start with a chunk value that has data. A retry of the pipeline run reads every chunk again.

**A chunk with no row is an empty chunk**, such as a month with no sales, and the other chunks load. In DAX its schema block has every column. In MDX it lacks columns ([An MDX statement with no row](#an-mdx-statement-with-no-row)), so an MDX chunk with no row does not fix the extract table's columns. The first chunk value with a row does, in `plan` as in a run, and the chunks before it are read first, one after another. An MDX chunk with no row that has only some of the other chunks' measures, or others, fails the extract, naming the chunk value: write the axes so that their columns are the same for every chunk value.

## Column names and `rename`

Names come from the server's and are shortened by a fixed rule: `[alias]` becomes `alias`, `Table[Column]` becomes `Column`, `[Measures].[Name]` becomes `Name`, `[Dim].[Hier].[Level].[MEMBER_CAPTION]` becomes `Level`, `[Dim].[Hier].[Level].[OTHER_PROPERTY]` becomes `Level OTHER_PROPERTY`, and anything else keeps the server's name. The short name is the one `columns`, `group_by` and `clustered_index` use. Two columns that shorten to the same name block the plan with `column_name_collision`, naming both: a DAX author aliases, an MDX author uses `rename`. A `rename` key that matches no column blocks with `rename_column_missing`.

## What an MDX author meets

Member columns and member properties are always `xsd:string`, whatever the key's type. A user hierarchy on rows gives one caption column per level; upper-level rows leave deeper columns null, and the All member's row has no caption. With no row axis the result is one row of measures. On Multidimensional, an MDX cell that raises an error reads as null, with nothing in the response to say so. On Tabular the same cell fails the statement. A DAX statement against a Multidimensional database works and is typed. One refusal was met there, on the Adventure Works sample: `CALCULATETABLE` with a filter on `'Date'[Date.Value]` is refused with `0xC13A009C`, because the attribute has a composite key, while `FILTER('Date', ...)` on the same column works.

## An MDX statement with no row

Analysis Services names the columns of an axis only when it has a member. An MDX result with no row therefore lacks the columns of its row axis, those of its column axis, or both, by where the statement has `NON EMPTY`. Tested in part: [what is tested](what-is-tested.md#an-mdx-statement-with-no-row).

- An MDX statement with no row, or every chunk of which has none, is an empty extract, and each strategy treats it as in the table under [Strategies](strategies.md). The columns it lacks are taken from the target, which keeps its definition: `full` with `allow_empty: true` empties the target and keeps every column of it.
- A column taken out of the statement goes with the next extract that has a row.
- On a first run there is no target to take columns from. `group_replace` and `merge` are refused until there is a row, and so is a `columns` or `rename` entry for a column the result lacks. `append`, and `full` with `allow_empty: true`, create the target with the columns there are, and the next run with rows brings the others. When the result has no column at all, no target is made, and the pipeline is blocked with `source_metadata_failed`.
- `NON EMPTY` on the row axis is safe. On the column axis it is safe with one measure. With several it leaves out a measure that has no value in the whole result, though others have: such a chunk has rows and other columns than the rest, and fails the extract, and without `chunks` the measure is gone from the target's definition. Leave it off the column axis there.

## Row order

The extract table promises no row order. An `ORDER BY` in a DAX or MDX statement means nothing to the target.
