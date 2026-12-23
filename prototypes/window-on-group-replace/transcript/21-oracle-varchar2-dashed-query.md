# Oracle VARCHAR2(7), counted by month

pipelines/measures.yaml

    source: ora
    query: SELECT * FROM SCOOT_TEST.SRC ORDER BY ID
    target: demo.dst
    strategy: group_replace
    group_by: [P]
    window: {column: P, period: month, length: 2}

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 3.7 s; every period was read; the newest period loaded is 2026-02
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"P","period":"month","written":"dashed","newest":"2026-02-01","source":"ora","reads":"query sha256:a66d8a0f887d"}

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 2.3 s; read P from 2026-01 on; the newest period loaded is 2026-02
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"P","period":"month","written":"dashed","newest":"2026-02-01","source":"ora","reads":"query sha256:a66d8a0f887d"}
    the target holds: 1=1, 2=1, 3=2, 4=2
