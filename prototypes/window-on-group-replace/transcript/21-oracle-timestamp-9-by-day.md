# Oracle TIMESTAMP(9), counted by day

pipelines/measures.yaml

    source: ora
    table: SCOOT_TEST.SRC
    target: demo.dst
    strategy: group_replace
    group_by: [P]
    window: {column: P, period: day, length: 2}

    $ scoot run
    succeeded: created dw.demo.dst with 4 rows in 747 ms; every period was read; the newest period loaded is 2026-03-01
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"P","period":"day","written":"date","newest":"2026-03-01","source":"ora","reads":"SCOOT_TEST.SRC"}

    $ scoot run
    succeeded: replaced 2 groups in dw.demo.dst: deleted 2 rows, inserted 2 rows in 4.5 s; read P from 2026-02-28 on; the newest period loaded is 2026-03-01
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"P","period":"day","written":"date","newest":"2026-03-01","source":"ora","reads":"SCOOT_TEST.SRC"}
    the target holds: 1=1, 2=1, 3=2, 4=2
