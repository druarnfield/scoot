# A window added to a pipeline, moved to another column, and dropped

    sql> CREATE TABLE demo.src (month char(7) NOT NULL, closed char(7) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('2026-05', '2026-06', 1), ('2026-06', '2026-07', 1), ('2026-07', '2026-08', 1), ('2026-08', '2026-09', 1)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month, closed]

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 1.0 s

Added. Nothing is recorded, so this run reads everything, as every run so far did. It needs no full refresh.

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month, closed]
    window:
      column: month
      period: month
      length: 2

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
    ! measures  group replace  dw.demo.dst  replace groups  unchanged   reads every period; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! measures
        grouped by month, closed
        warning: measures reads every period this time and not a window of 2: no newest period is recorded for the target
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    warning: measures reads every period this time and not a window of 2: no newest period is recorded for the target
    succeeded: replaced 4 groups in dw.demo.dst: deleted 4 rows, inserted 4 rows in 778 ms; every period was read; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 485 ms; read month from 2026-07 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"dashed","newest":"2026-08-01","source":"src","reads":"demo.src"}

Moved to another column: read whole once more, then a window again.

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month, closed]
    window:
      column: closed
      period: month
      length: 2

    $ scoot run
    warning: measures reads every period this time and not a window of 2: the recorded period is of the column month
    succeeded: replaced 4 groups in dw.demo.dst: deleted 4 rows, inserted 4 rows in 330 ms; every period was read; the newest period loaded is 2026-09
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"closed","period":"month","written":"dashed","newest":"2026-09-01","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 922 ms; read closed from 2026-08 on; the newest period loaded is 2026-09
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"closed","period":"month","written":"dashed","newest":"2026-09-01","source":"src","reads":"demo.src"}

Dropped: every run reads everything, and the record goes.

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month, closed]

    $ scoot run
    succeeded: replaced 4 groups in dw.demo.dst: deleted 4 rows, inserted 4 rows in 182 ms
    the target holds: 2026-05, 2026-06, 2026-07, 2026-08
