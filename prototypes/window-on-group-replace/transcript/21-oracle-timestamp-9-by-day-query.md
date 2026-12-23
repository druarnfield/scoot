# Oracle TIMESTAMP(9), counted by day

pipelines/measures.yaml

    source: ora
    query: SELECT * FROM SCOOT_TEST.SRC ORDER BY ID
    target: demo.dst
    strategy: group_replace
    group_by: [P]
    window: {column: P, period: day, length: 2}

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 513 ms; every period was read; the newest period loaded is 2026-03-01
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"P","period":"day","written":"date","newest":"2026-03-01","source":"ora","reads":"query sha256:0871875dc66a"}

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 695 ms; read P from 2026-02-28 on; the newest period loaded is 2026-03-01
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"P","period":"day","written":"date","newest":"2026-03-01","source":"ora","reads":"query sha256:0871875dc66a"}
    the target holds: 1=1, 2=1, 3=2, 4=2
