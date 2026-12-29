# Read an SSAS model in chunks

For the author whose DAX or MDX statement returns too much for one read: how to split it by the values of a column, so that scoot reads it as several statements and a run can load only the periods you name.

You'll need:

- An SSAS source that scoot can reach, Tabular or Multidimensional, and its database's name.
- A read-only account with a role on that database. [The account](../reference/ssas-source.md#the-account) has the smallest grant that works.
- A column to split by, such as a year, a month or a territory. Every row belongs to exactly one of its values.

## The project

The examples read the model of the Adventure Works warehouse. Its tables have other names than the tables the other how-to pages read: `'Internet Sales'` here is the warehouse's table of orders taken over the internet, and not `Sales.SalesOrderHeader`.

```yaml
# sources/adventure_works_model.yaml
type: ssas
host: {env: ADVENTURE_WORKS_MODEL_HOST}
database: {env: ADVENTURE_WORKS_MODEL_DATABASE}
user: {env: ADVENTURE_WORKS_MODEL_USER}
password: {env: ADVENTURE_WORKS_MODEL_PASSWORD}
```

```yaml
# pipelines/sales/internet_sales.yaml
source: adventure_works_model
query_file: sales/internet_sales.dax
chunks:
  type: integer
  values: [2011, 2012, 2013, 2014]
target: sales.internet_sales
strategy: group_replace
group_by: [Order Year]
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

   Each chunk logs a line as it finishes, and the pipeline's last line has the rows of all of them:

   ```
   PLACEHOLDER
   ```

## Load only the periods you name

A pipeline on an SSAS source has no watermark, so the list of chunk values is how you read less. To load one year again, name that year alone and run:

```yaml
# part of a pipeline file
chunks:
  type: integer
  values: [2014]
```

With `group_replace` the run replaces the rows of 2014 and the other years stay as they were.

## Take the values from the model

When the values change, as months do, let a values statement list them. Give `chunks` a `query` or a `query_file` in place of `values`, and leave `type` out: it comes from the statement's one column.

```yaml
# part of a pipeline file
chunks:
  query: EVALUATE DISTINCT(SELECTCOLUMNS('Internet Sales', "Order Year", YEAR('Internet Sales'[Order Date])))
```

`plan` then runs the values statement to its end to find a first chunk value, so it is no longer free. A values statement that returns no value, a duplicate or a null fails the pipeline run with `invalid_chunk_values`.

## Read more chunks at once, or fewer

Scoot reads four chunks at a time. `chunk_connections` on the source changes that: lower it for a server that is busy, raise it for one with room.

```yaml
# part of a source file
chunk_connections: 2
```

## What to expect

- **A chunk with no row is an empty chunk,** such as a month with no sales, and the other chunks load.
- **A failed chunk fails the pipeline run.** Scoot tries a chunk up to three times after a lost connection, and then the extract fails naming the chunk value. The target stays as it was.
- **A retry reads every chunk again.** There is no resume by chunk.
- **Each chunk has its own time limit,** `time_limit_minutes`, 30 minutes unless you set it.

## Related

- [The statement of an SSAS pipeline](../reference/ssas-statements.md): chunks, column names, and what an MDX result with no row does.
- [An SSAS source](../reference/ssas-source.md): every key of the source file.
- [Operating an SSAS source](../reference/operating-an-ssas-source.md): the time limit, the retries and the log lines.
- [Strategies](../reference/strategies.md): what `group_replace` leaves in the target.
