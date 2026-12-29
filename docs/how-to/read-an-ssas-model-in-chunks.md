# Read an SSAS model in chunks

For the author whose DAX or MDX statement returns too much for one read: how to split it by the values of a column, so that scoot reads it as several statements and a run can load only the periods you name.

You'll need:

- An SSAS source that scoot can reach, Tabular or Multidimensional, and its database's name.
- A read-only account with a role on that database. [The account](../reference/ssas-source.md#the-account) has the smallest grant that works.
- A column to split by, such as a year, a month or a territory. Every row belongs to exactly one of its values.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

Tested in part: this page was followed with a DAX statement on a Tabular model, as an administrator. An MDX statement, a Multidimensional model, a chunk that fails and an account that isn't an administrator were not run ([what is tested](../reference/what-is-tested.md#the-how-to-pages)).

## The project

The examples read the model of the Adventure Works warehouse. Its tables have other names than the tables the other how-to pages read: `'Internet Sales'` here is the warehouse's table of orders taken over the internet, and not `Sales.SalesOrderHeader`.

```yaml
# sources/aw_model.yaml
type: ssas
host: {env: AW_MODEL_HOST}
database: {env: AW_MODEL_DATABASE}
user: {env: AW_MODEL_USER}
password: {env: AW_MODEL_PASSWORD}
```

```yaml
# pipelines/sales/internet_sales.yaml
source: aw_model
query_file: sales/internet_sales.dax
chunks:
  type: integer
  values: [2010, 2011, 2012, 2013, 2014]
target: sales.internet_sales
strategy: group_replace
group_by: [Order Year]
columns:
  Sales Order Number: {type: nvarchar(20)}
```

```dax
// queries/sales/internet_sales.dax
EVALUATE
SELECTCOLUMNS(
  FILTER('Internet Sales', YEAR('Internet Sales'[Order Date]) = <<chunk>>),
  "Order Year", YEAR('Internet Sales'[Order Date]),
  "Sales Order Number", 'Internet Sales'[Sales Order Number],
  "Sales Order Line Number", 'Internet Sales'[Sales Order Line Number],
  "Product Id", 'Internet Sales'[Product Id],
  "Order Quantity", 'Internet Sales'[Order Quantity],
  "Sales Amount", 'Internet Sales'[Sales Amount],
  "Order Date", 'Internet Sales'[Order Date]
)
```

The `columns` entry gives `Sales Order Number` a length. An SSAS result doesn't give a string's, and without the entry the column lands as `nvarchar(4000)`, with a warning in the plan.

## Split the statement

1. Put `<<chunk>>` in the statement where one value of the column goes. In the file above it is the year that `FILTER` keeps.

2. Return the column itself as well, here as `Order Year`. `group_by` names it, so that a run replaces the rows of the years it read and leaves the others alone.

3. List the values under `chunks` in the pipeline, with their `type`: `text`, `integer` or `date`. Scoot sends one statement for each value and rewrites nothing else. [Chunks](../reference/ssas-statements.md#chunks) has what scoot writes at the placeholder for each type.

4. Run `scoot plan` in the project's folder. It reads the columns from the first chunk value's statement, and no rows.

   ```
   scoot plan
   ```

5. Run the pipeline:

   ```
   scoot run
   ```

   Each chunk logs a line as it finishes, in the order they finish, and the pipeline's last line has the rows of all of them:

   ```
   2026-12-29T10:41:08Z INFO internet_sales chunk 2010 finished: 14 rows in 0.2 s
   2026-12-29T10:41:09Z INFO internet_sales chunk 2014 finished: 1,970 rows in 0.3 s
   2026-12-29T10:41:09Z INFO internet_sales chunk 2011 finished: 2,216 rows in 0.4 s
   2026-12-29T10:41:09Z INFO internet_sales chunk 2012 finished: 3,397 rows in 0.6 s
   2026-12-29T10:41:16Z INFO internet_sales chunk 2013 finished: 52,801 rows in 7.0 s
   2026-12-29T10:41:16Z INFO internet_sales succeeded: created landing_zone.sales.internet_sales with 60,398 rows in 8.4 s
   ```

## Load only the periods you name

A pipeline on an SSAS source has no watermark, so the list of chunk values is how you read less. To load one year again, name that year alone and run:

```yaml
# part of a pipeline file
chunks:
  type: integer
  values: [2014]
```

With `group_replace` the run replaces the rows of 2014 and the other years stay as they were:

```
2026-12-29T10:41:30Z INFO internet_sales succeeded: replaced 1 group in landing_zone.sales.internet_sales: deleted 1,970 rows, inserted 1,970 rows in 1.2 s
```

## Take the values from the model

When the values change, as months do, let a values statement list them. Give `chunks` a `query` or a `query_file` in place of `values`, and leave `type` out: it comes from the statement's one column.

```yaml
# part of a pipeline file
chunks:
  query: EVALUATE DISTINCT(SELECTCOLUMNS('Internet Sales', "Order Year", YEAR('Internet Sales'[Order Date])))
```

`plan` then runs the values statement to its end to find a first chunk value, so it is no longer free. A values statement that returns no value, a duplicate or a null fails the pipeline run with `invalid_chunk_values`.

## Read more chunks at once, or fewer

Scoot reads four chunks at a time. `chunk_connections` on the source changes that:

```yaml
# part of a source file
chunk_connections: 2
```

## What to expect

- **A chunk with no row is an empty chunk,** such as a month with no sales, and the other chunks load. Its line says `0 rows`.
- **A failed chunk fails the pipeline run.** Scoot tries a chunk up to three times after a lost connection, and then the extract fails naming the chunk value. The target stays as it was.
- **A retry reads every chunk again.** There is no resume by chunk.
- **Each chunk has its own time limit,** `time_limit_minutes`, 30 minutes unless you set it.

## Related

- [The statement of an SSAS pipeline](../reference/ssas-statements.md): chunks, column names, and what an MDX result with no row does.
- [An SSAS source](../reference/ssas-source.md): every key of the source file.
- [Operating an SSAS source](../reference/operating-an-ssas-source.md): the time limit, the retries and the log lines.
- [Strategies](../reference/strategies.md): what `group_replace` leaves in the target.
