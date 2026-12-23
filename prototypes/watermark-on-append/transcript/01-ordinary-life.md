# First run, later runs, a failed run, a full refresh

    sql> CREATE TABLE demo.src (id int NOT NULL, name nvarchar(20) NOT NULL)

    sql> INSERT INTO demo.src VALUES (1, N'one'), (2, N'two')

pipelines/orders.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: append
    watermark: id

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    The state schema _scoot does not exist: the first run creates it, and until then no target is a managed target.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION        DEFINITION  NOTES
    ! orders    append    dw.demo.dst  CREATE TABLE  new         reads every row, then keeps a watermark on id
    
    Details (only pipelines marked ! or x)
    
    ! orders   first run: creates the table dw.demo.dst
        + id    int
        + name  nvarchar(20)
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run
    succeeded: created dw.demo.dst with 2 rows in 804 ms; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}

Nothing new at the source: a retry without a run key loads nothing.

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 897 ms; the watermark on id is 2
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}
    the target holds: 1, 2

    sql> INSERT INTO demo.src VALUES (3, N'three')

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION  DEFINITION  NOTES
      orders    append    dw.demo.dst  insert  unchanged   reads id past 2
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

The run fails inside the control transaction, after the rows and the watermark were written and before the commit.

    $ scoot run
    failed: apply_failed: could not record the pipeline run with the change to dw.demo.dst: the prototype broke the run at before_commit
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"2","source":"src","reads":"demo.src"}
    the target holds: 1, 2

    $ scoot run
    succeeded: inserted 1 row into dw.demo.dst in 549 ms; the watermark on id is 3
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"3","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3

    sql> INSERT INTO demo.src VALUES (4, N'four')

The commit lands and its answer is lost. The retry has no run key.

    $ scoot run
    warning: the commit of the change to dw.demo.dst returned an error, and the pipeline run's row says it landed: the prototype broke the run at after_commit
    succeeded: inserted 1 row into dw.demo.dst in 485 ms; the watermark on id is 4
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"4","source":"src","reads":"demo.src"}

    $ scoot run
    succeeded: the extract is empty, dw.demo.dst is unchanged in 247 ms; the watermark on id is 4
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"4","source":"src","reads":"demo.src"}
    the target holds: 1, 2, 3, 4

    sql> DELETE FROM demo.src WHERE id = 1

    $ scoot plan --full-refresh
    scoot plan   project demo   environment test   1 pipeline selected   --full-refresh
    Metadata only: no source rows were read.
    
      PIPELINE  STRATEGY  TARGET                                     ACTION              DEFINITION  NOTES
    ! orders    append    dw.demo.dst  DISCARD AND RELOAD  unchanged   4 rows discarded; reads every row, then keeps a watermark on id
    
    Details (only pipelines marked ! or x)
    
    ! orders   discards and reloads dw.demo.dst: its 4 rows are discarded
    
    Plan: 1 would run, 0 blocked, 0 skipped, 0 warnings.

    $ scoot run --full-refresh
    succeeded: full refresh: discarded the 4 rows of dw.demo.dst and loaded 3 rows in 369 ms; the watermark on id is 4
    _scoot.load_state: dw.demo.dst | watermark | format 1 | {"column":"id","family":"number","value":"4","source":"src","reads":"demo.src"}
    the target holds: 2, 3, 4
