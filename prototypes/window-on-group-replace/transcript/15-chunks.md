# A chunked extract: the window picks the chunks (fake SSAS server)

pipelines/measures.yaml

    source: cube
    language: dax
    query: EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>)
    chunks:
      query: EVALUATE VALUES(Sales[Month])
    target: demo.dst
    strategy: group_replace
    group_by: [Month]
    window:
      column: Month
      period: month
      length: 2

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 451 ms; every period was read (4 of 4 chunks); the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"Month","period":"month","written":"dashed","newest":"2026-08-01","source":"cube","reads":"query sha256:dde566bdcb9c"}

July is restated and September arrives. The values statement returns five months.

    $ scoot plan 
    scoot plan   project demo   environment test   1 pipeline selected
    Metadata only: no source rows were read. A clean plan does not prove the account may read the rows.
    
      PIPELINE  STRATEGY       TARGET                                     ACTION          DEFINITION  NOTES
    ! measures  group replace  dw.demo.dst  replace groups  unchanged   reads Month from 2026-07 on (2 back from 2026-08), 3 of 5 chunks: 2026-07, 2026-08, 2026-09; 1 warning
    
    Details (only pipelines marked ! or x)
    
    ! measures
        grouped by Month
        warning: Month is a string whose length an SSAS result does not give, and lands as nvarchar(4000); declare its type under the pipeline's columns to give it its own
    
    Plan: 1 would run, 0 blocked, 0 skipped, 1 warning.

    $ scoot run
    succeeded: replaced 3 groups in dw.demo.dst: deleted 2 rows, inserted 3 rows in 372 ms; read Month from 2026-07 on (3 of 5 chunks); the newest period loaded is 2026-09
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"Month","period":"month","written":"dashed","newest":"2026-09-01","source":"cube","reads":"query sha256:dde566bdcb9c"}

Statements sent by that plan and that run together: 6 (the values statement twice, one chunk for plan, three for run).
    the target holds: 2026-05=1, 2026-06=1, 2026-07=2, 2026-08=1, 2026-09=1

August is withdrawn: the values statement no longer returns it, so nothing is asked and nothing is said, whatever `vanished` is.

pipelines/measures.yaml

    source: cube
    language: dax
    query: EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>)
    chunks:
      query: EVALUATE VALUES(Sales[Month])
    target: demo.dst
    strategy: group_replace
    group_by: [Month]
    window:
      column: Month
      period: month
      length: 2
      vanished: remove

    $ scoot run
    succeeded: replaced 1 group in dw.demo.dst: deleted 1 row, inserted 1 row in 606 ms; read Month from 2026-08 on (1 of 4 chunks); the newest period loaded is 2026-09
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"Month","period":"month","written":"dashed","newest":"2026-09-01","source":"cube","reads":"query sha256:dde566bdcb9c"}
    the target holds: 2026-05, 2026-06, 2026-07, 2026-08, 2026-09
