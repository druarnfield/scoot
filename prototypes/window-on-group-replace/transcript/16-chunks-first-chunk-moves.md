# STRAIN: the first chunk of the window is blank in a measure (fake SSAS server)

pipelines/measures.yaml

    source: cube
    language: dax
    query: EVALUATE FILTER(Sales, Sales[Month] = <<chunk>>)
    chunks:
      type: text
      values: ["2026-05", "2026-06", "2026-07", "2026-08"]
    target: demo.dst
    strategy: group_replace
    group_by: [Month]
    window:
      column: Month
      period: month
      length: 2

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 765 ms; every period was read (4 of 4 chunks); the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"Month","period":"month","written":"dashed","newest":"2026-08-01","source":"cube","reads":"query sha256:dde566bdcb9c"}

The window begins at July, which holds no amount. SSAS types an all-blank column xsd:long, and the first chunk fixes the columns.

    $ scoot run
    failed: definition_change_needs_full_refresh: the definition of dw.demo.dst changed in a way a group replace pipeline cannot apply in place: column Amount changed from decimal(19,4) to bigint; run with --full-refresh to replace the table, which discards the 4 rows it holds and loads the current extract
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"Month","period":"month","written":"dashed","newest":"2026-08-01","source":"cube","reads":"query sha256:dde566bdcb9c"}
