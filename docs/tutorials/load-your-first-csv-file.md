# Load your first CSV file

For someone who has never used scoot: in this tutorial you load a CSV file of 500 sales orders into a table on a SQL Server, and see that a second run doesn't load it twice. It takes about 20 minutes.

This tutorial needs scoot 0.3.0, which isn't released yet. Until it is, step 4 has no image to download.

Along the way you write a small **project**: three YAML files that say where the data is, what to read and where it goes. The words in bold are scoot's own, and the [glossary](../../GLOSSARY.md) defines them.

## Before you start

- [Docker](https://docs.docker.com/get-started/get-docker/), running. The SQL Server and scoot both run in containers, so neither needs installing. The first command that uses an image downloads it, which takes a few minutes.
- [Git](https://git-scm.com/downloads), to fetch the data file.
- A terminal. The commands are written for bash or zsh. Give every one of them in the same window, because step 4 makes a short name that only that window knows.

## 1. Clone the repository

The data file for this tutorial is in scoot's repository, so we start by cloning it, in any folder you like:

```sh
git clone https://github.com/druarnfield/scoot.git
```

Git prints `Cloning into 'scoot'...` and makes a folder named `scoot`.

## 2. Start a SQL Server

Scoot needs a SQL Server to load into. Start one in a container named `scoot-tutorial-sql`:

```sh
docker run --name scoot-tutorial-sql -e ACCEPT_EULA=Y -e MSSQL_SA_PASSWORD='Scoot-tutorial-1' -d mcr.microsoft.com/mssql/server:2022-latest
```

Docker prints the new container's id, a long line of letters and digits. The server needs up to a minute to start. If Docker says instead that the name is already in use, a container is left from an earlier try: remove it with `docker rm -f scoot-tutorial-sql` and give the command again.

Scoot loads into a database that's already there, so we make one, named `adventure_works`:

```sh
docker exec scoot-tutorial-sql /opt/mssql-tools18/bin/sqlcmd -C -U sa -P 'Scoot-tutorial-1' -Q "CREATE DATABASE adventure_works"
```

If it prints nothing, it worked. If it prints `Login timeout expired` or `Login failed`, alone or among other lines, the server is still starting: wait ten seconds and give the command again.

## 3. Make a folder with the data file

Make a folder for your project beside the clone, go into it, and copy the data file from the clone. The last command shows you the top of the file:

```sh
mkdir -p first-csv-file/sources first-csv-file/pipelines first-csv-file/data
cd first-csv-file
cp ../scoot/docs/tutorials/first-csv-file/data/sales-orders.csv data/
head -n 2 data/sales-orders.csv
```

You see its header and its first order:

```text
sales_order_id,revision_number,order_date,due_date,ship_date,status,online_order_flag,sales_order_number,purchase_order_number,account_number,customer_id,sales_person_id,territory_id,bill_to_address_id,ship_to_address_id,ship_method_id,credit_card_id,credit_card_approval_code,currency_rate_id,sub_total,tax_amt,freight,total_due,comment,rowguid,modified_date
43659,10,2022-05-30 00:00:00.000,2022-06-11 00:00:00.000,2022-06-06 00:00:00.000,5,0,SO43659,PO522145787,10-4020-000676,29825,279,5,985,985,5,16281,105041Vi84182,,20565.6206,1971.5149,616.0984,23153.2339,,79B65321-39CA-4115-9CBA-8FE0903E12E6,2022-06-06 00:00:00.000
```

The file comes from Microsoft's Adventure Works sample database: the first 500 orders of its table `SalesOrderHeader`, written as CSV with a header. Microsoft publishes the sample under the [MIT licence](first-csv-file/ADVENTURE-WORKS-LICENSE.txt).

## 4. Give scoot a short name

Scoot runs from its image, and the `docker run` command that does it is long. Make `scoot` a short name for it, so the commands that follow stay readable:

```sh
scoot() { docker run --rm --network container:scoot-tutorial-sql -e TUTORIAL_SQL_PASSWORD='Scoot-tutorial-1' -v "$PWD":/project:ro ghcr.io/druarnfield/scoot:0.3.0 "$@"; }
```

The short name joins the SQL Server's network, so scoot reaches the server at `localhost`. It also passes the password in a variable and shows scoot your folder as `/project`. Try it, and read the first line it prints:

```sh
scoot --version
```

```text
scoot 0.3.0
```

## 5. Write the project

The project is three files. Write each one in your folder with a text editor, under the name its first line gives. That line is a comment, and stays in the file.

The project file names the project and one **environment**, `dev`: the SQL Server and the database that scoot loads into. A password is never written in a file, so the file names the variable that holds it. The last line, `trust_server_certificate: true`, is there because the container's certificate is self-signed, and scoot refuses one it can't check.

```yaml
# scoot_project.yaml
name: first_csv_file
engine: 0.3.0
default_environment: dev
environments:
  dev:
    host: localhost
    database: adventure_works
    user: sa
    password: {env: TUTORIAL_SQL_PASSWORD}
    trust_server_certificate: true
```

The **source** file says where the data is: a folder of files, as scoot sees it. That's `/project/data`, because the short name shows scoot your folder as `/project`.

```yaml
# sources/adventure_works.yaml
type: local
root: /project/data
```

The **pipeline** file says which file to read, which of its columns to load and with what types, and the **target** table they go to. Its **strategy**, `append`, adds the rows of each new file to the table. Scoot guesses nothing from the file: a column you don't declare isn't loaded.

```yaml
# pipelines/sales_orders.yaml
source: adventure_works
files: sales-orders.csv
format: csv
target: sales.orders
strategy: append
columns:
  sales_order_id: {type: int, nullable: false}
  order_date: date
  sales_order_number: nvarchar(25)
  customer_id: int
  total_due: "decimal(19,4)"
```

## 6. Check the files

`validate` checks the three files without connecting to anything, so it's the quick way to catch a slip of the keyboard:

```sh
scoot validate
```

You see:

```text
The project is valid: 3 files checked.
Environment variables referenced: TUTORIAL_SQL_PASSWORD
```

If it lists a problem instead, it names the file and the line: correct the file and validate again.

## 7. Preview the data file

`preview` shows what the pipeline would read from the file, and loads nothing. Ask for the first record:

```sh
scoot preview sales_orders --records 1
```

You see each column you declared, where it is in the file, and each value as the file has it and as it becomes:

```text
Preview of sales_orders: the csv file sales-orders.csv on the source adventure_works.

  COLUMN              IN THE FILE         POSITION  DECLARED       LANDS AS
  sales_order_id      sales_order_id      1         int            int
  order_date          order_date          3         date           date
  sales_order_number  sales_order_number  8         nvarchar(25)   nvarchar(25)
  customer_id         customer_id         11        int            int
  total_due           total_due           23        decimal(19,4)  decimal(19,4)

Not loaded, as the pipeline's columns leave them out: revision_number (the 2nd), due_date (the 4th), ship_date (the 5th), status (the 6th), online_order_flag (the 7th), purchase_order_number (the 9th), account_number (the 10th), sales_person_id (the 12th), territory_id (the 13th), bill_to_address_id (the 14th), ship_to_address_id (the 15th), ship_method_id (the 16th), credit_card_id (the 17th), credit_card_approval_code (the 18th), currency_rate_id (the 19th), sub_total (the 20th), tax_amt (the 21st), freight (the 22nd), comment (the 24th), rowguid (the 25th), modified_date (the 26th).

The first 1 of its 500 records, each value as the file has it and as it becomes:

  record 1
    sales_order_id      "43659"                    43659
    order_date          "2022-05-30 00:00:00.000"  2022-05-30
    sales_order_number  "SO43659"                  SO43659
    customer_id         "29825"                    29825
    total_due           "23153.2339"               23153.2339

--records N shows the first N records, and --all-records every one.
```

## 8. Plan the run

`plan` connects to the SQL Server and shows what a run would do. It writes nothing, so you can give it as often as you like:

```sh
scoot plan
```

You see that a run would make the table `sales.orders` and read one new data file:

```text
scoot plan   project first_csv_file   environment dev   1 pipeline selected
Metadata only: no source rows were read, no row of a data file was read into a table, and nothing was written.
No data file was fetched or opened: a plan lists data files, so it cannot show a header that lacks a column or a value that does not fit: scoot preview PIPELINE does.
A plan does not look for loaded content under a new name: a run of an append pipeline warns of it.
The state schema _scoot does not exist: the first run creates it, and until then no target is a managed target.

  PIPELINE      STRATEGY  TARGET                        ACTION        DEFINITION  NOTES
! sales_orders  append    adventure_works.sales.orders  CREATE TABLE  new         1 of 1 matching file: 1 new; 1 name listed; creates schema

Details (only pipelines marked ! or x)

! sales_orders   first run: creates the schema and the table adventure_works.sales.orders
    files: 1 name listed, 1 matched
    reads 1 data file: 1 new
      sales-orders.csv
    + sales_order_id      int NOT NULL
    + order_date          date
    + sales_order_number  nvarchar(25)
    + customer_id         int
    + total_due           decimal(19,4)

Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.
```

## 9. Run it

The plan says one pipeline would run. Now load the file:

```sh
scoot run
```

You see one line for each thing the **run** did, ending with `1 succeeded`. Your times and the id of your run will differ from these:

```text
2026-12-29T05:21:28Z INFO - run 01a2c03f-0f90-7816-a889-8fdb00ce374f started: project first_csv_file, environment dev, 1 pipeline
2026-12-29T05:21:28Z INFO sales_orders started: append into adventure_works.sales.orders
2026-12-29T05:21:28Z INFO sales_orders file sales-orders.csv finished: 500 rows, 128,978 bytes in 0.0 s
2026-12-29T05:21:28Z INFO sales_orders extract finished: 500 rows in 34 ms
2026-12-29T05:21:28Z INFO sales_orders check finished: 500 rows in 36 ms
2026-12-29T05:21:28Z INFO sales_orders load finished: 500 rows in 129 ms
2026-12-29T05:21:29Z INFO sales_orders apply finished: 500 rows in 922 ms
2026-12-29T05:21:29Z INFO sales_orders succeeded: created adventure_works.sales.orders with 500 rows in 1.3 s; from 1 data file
2026-12-29T05:21:29Z INFO - run 01a2c03f-0f90-7816-a889-8fdb00ce374f succeeded in 1.4 s: 1 succeeded
```

## 10. Look at the rows

Let's see what landed. Ask the SQL Server for the first three orders of the new table:

```sh
docker exec scoot-tutorial-sql /opt/mssql-tools18/bin/sqlcmd -C -U sa -P 'Scoot-tutorial-1' -d adventure_works -Q "SELECT TOP 3 sales_order_id, order_date, sales_order_number, total_due FROM sales.orders ORDER BY sales_order_id"
```

You see the orders of the file, with the types you declared:

```text
sales_order_id order_date       sales_order_number        total_due
-------------- ---------------- ------------------------- ---------------------
         43659       2022-05-30 SO43659                              23153.2339
         43660       2022-05-30 SO43660                               1457.3288
         43661       2022-05-30 SO43661                              36865.8012

(3 rows affected)
```

## 11. Run it again

Run it a second time, with the same command. Nothing loads, and that's the point: scoot records each data file it has loaded.

```sh
scoot run
```

You see that the file is loaded already, and that the table is as it was:

```text
2026-12-29T05:21:32Z INFO - run 01a2c03f-1e23-7ca0-9556-fe34ca570eca started: project first_csv_file, environment dev, 1 pipeline
2026-12-29T05:21:32Z INFO sales_orders started: append into adventure_works.sales.orders
2026-12-29T05:21:32Z INFO sales_orders succeeded: no new data file: the 1 matching file is loaded already, and adventure_works.sales.orders is as it was in 451 ms
2026-12-29T05:21:32Z INFO - run 01a2c03f-1e23-7ca0-9556-fe34ca570eca succeeded in 582 ms: 1 succeeded
```

## 12. Ask how the last run ended

`status` shows how each pipeline's last run ended, from what scoot recorded:

```sh
scoot status
```

You see the second run, at your own times, which succeeded and read no rows:

```text
scoot status   project first_csv_file   environment dev   1 pipeline

PIPELINE      OUTCOME    STARTED (UTC)        DURATION  ROWS IN  LAST SUCCESS (UTC)
sales_orders  succeeded  2026-12-29 05:21:32  456 ms    0        2026-12-29 05:21:32
```

## What you made

You wrote a project of three files, checked it, previewed its data file, and loaded 500 orders into a table that scoot made. A second run loaded nothing, because scoot had recorded the file.

When you're done, remove the SQL Server and its data:

```sh
docker rm -f scoot-tutorial-sql
```

Next: [Load a folder of CSV files, each once](../how-to/load-a-folder-of-csv-files-each-once.md) loads a folder that gains a file a day, [the project file](../reference/project-file.md) has every key of `scoot_project.yaml`, and [the index](../README.md) lists the other pages by what you are trying to do.
