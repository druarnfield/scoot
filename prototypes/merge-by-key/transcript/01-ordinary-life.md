# First run, a changed row and a new one, a retry, a failed run, a full refresh

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-20 09:00'), (2, N'open', '2026-12-20 10:00')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION        DEFINITION  NOTES
    ! orders    merge     dw.demo.dst  CREATE TABLE  new         reads every row, then keeps a watermark on changed_at
    
    Details (only pipelines marked ! or x)
    
    ! orders   first run: creates the table dw.demo.dst
        one row for each id
        + id          int
        + status      nvarchar(10)
        + changed_at  datetime2(3)
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 816 ms; the watermark on changed_at is 2026-12-20 10:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 10:00:00.000000","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET status = N'paid', changed_at = '2026-12-21 09:00' WHERE id = 1

    sql> INSERT INTO demo.src VALUES (3, N'open', '2026-12-21 10:00')

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
      orders    merge     dw.demo.dst  merge   unchanged   reads changed_at from 2026-12-20 10:00:00.000000 on
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

Three rows are read: the two that changed, and row 2, which holds the watermark's own value. It replaces itself.

    $ scoot run
    succeeded: merged 3 rows into dw.demo.dst: replaced 2 rows, added 1 row in 1.2 s; the watermark on changed_at is 2026-12-21 10:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 10:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-paid, 2-open, 3-open

Nothing new, no run key: only the newest row is read again.

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 2.8 s; the watermark on changed_at is 2026-12-21 10:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 10:00:00.000000","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET status = N'sent', changed_at = '2026-12-22 09:00' WHERE id = 1

The run fails after the rows and the watermark were written and before the commit.

    $ scoot run
    failed: apply_failed: could not record the pipeline run with the change to dw.demo.dst: the prototype broke the run at before_commit
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-21 10:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-paid, 2-open, 3-open

The commit lands and its answer is lost; the retry has no run key.

    $ scoot run
    warning: the commit of the change to dw.demo.dst returned an error, and the pipeline run's row says it landed: the prototype broke the run at after_commit
    succeeded: merged 2 rows into dw.demo.dst: replaced 2 rows, added 0 rows in 712 ms; the watermark on changed_at is 2026-12-22 09:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-22 09:00:00.000000","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: merged 1 row into dw.demo.dst: replaced 1 row, added 0 rows in 531 ms; the watermark on changed_at is 2026-12-22 09:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-22 09:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-sent, 2-open, 3-open

    $ scoot plan --full-refresh
    scoot plan   project demo   environment test   1 pipeline selected   --full-refresh
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION              DEFINITION  NOTES
    ! orders    merge     dw.demo.dst  DISCARD AND RELOAD  unchanged   3 rows discarded; reads every row, then keeps a watermark on changed_at
    
    Details (only pipelines marked ! or x)
    
    ! orders   discards and reloads dw.demo.dst: its 3 rows are discarded
        one row for each id
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run --full-refresh
    succeeded: full refresh: discarded the 3 rows of dw.demo.dst and loaded 3 rows in 492 ms; the watermark on changed_at is 2026-12-22 09:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-22 09:00:00.000000","source":"src","reads":"demo.src"}
