# The mirror catches up days after an outage

    sql> CREATE TABLE demo.src (id int NOT NULL, status nvarchar(10) NOT NULL, changed_at datetime2(3) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'open', '2026-12-14 09:00'), (2, N'open', '2026-12-15 09:00'), (3, N'open', '2026-12-19 10:00')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: merge
    key: [id]
    watermark: changed_at
    overlap: 1 day

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 749 ms; the watermark on changed_at is 2026-12-19 10:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-19 10:00:00.000000","source":"src","reads":"demo.src"}

The ordinary case: a row 20 hours late is inside the overlap. It is close to the edge, and the run says so.

    sql> INSERT INTO demo.src VALUES (4, N'open', '2026-12-18 14:00'), (5, N'open', '2026-12-20 09:00')

    $ scoot run
    warning: a row arrived 20h0m below the watermark, close to the overlap of 1 day: others may have been later still and missed; run with --sweep to look for them
    succeeded: merged 3 rows into dw.demo.dst: replaced 1 row, added 2 rows in 790 ms; the watermark on changed_at is 2026-12-20 09:00:00.000000; 1 row arrived below the watermark, the furthest by 20h0m
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 09:00:00.000000","source":"src","reads":"demo.src"}

After an outage the mirror delivers a row that is 4 days old, and an old change to row 2.

    sql> INSERT INTO demo.src VALUES (6, N'open', '2026-12-16 09:00')

    sql> UPDATE demo.src SET status = N'paid', changed_at = '2026-12-16 10:00' WHERE id = 2

    $ scoot run
    succeeded: merged 2 rows into dw.demo.dst: replaced 2 rows, added 0 rows in 1.1 s; the watermark on changed_at is 2026-12-20 09:00:00.000000
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 09:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-open, 2-open, 3-open, 4-open, 5-open

Both are missed in silence. A sweep finds them.

    $ scoot plan --sweep
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
      orders    merge     dw.demo.dst  merge   unchanged   reads changed_at from 2026-12-19 09:00:00.000000 on (the watermark 2026-12-20 09:00:00.000000 less 1 day); sweeps: compares the key and changed_at of every row, and reads those below that are missing or differ
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run --sweep
    succeeded: merged 4 rows into dw.demo.dst: replaced 3 rows, added 1 row in 817 ms; the watermark on changed_at is 2026-12-20 09:00:00.000000; the sweep compared 6 rows in 476 ms: 1 missing, 1 different, read again in 1 range; 2 rows arrived below the watermark, the furthest by 96h0m
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 09:00:00.000000","source":"src","reads":"demo.src"}
    the target holds: 1-open, 2-paid, 3-open, 4-open, 5-open, 6-open

A second sweep finds nothing.

    $ scoot run --sweep
    succeeded: merged 2 rows into dw.demo.dst: replaced 2 rows, added 0 rows in 519 ms; the watermark on changed_at is 2026-12-20 09:00:00.000000; the sweep compared 6 rows in 202 ms: 0 missing, 0 different, read again in 0 ranges
    _scoot.targets: dw.demo.dst | merge | ["id"]
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"changed_at","family":"datetime","value":"2026-12-20 09:00:00.000000","source":"src","reads":"demo.src"}
