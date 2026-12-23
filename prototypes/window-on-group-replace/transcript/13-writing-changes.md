# The source starts to write 2026-08 where it wrote 202608

    sql> CREATE TABLE demo.src (month varchar(7) NOT NULL, amount int NOT NULL)

    sql> INSERT INTO demo.src VALUES ('202606', 1), ('202607', 1), ('202608', 1)

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month]
    window:
      column: month
      period: month
      length: 3

    $ scoot run
    succeeded: created dw.demo.dst with 3 rows in 2.0 s; every period was read; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"digits","newest":"2026-08-01","source":"src","reads":"demo.src"}

    sql> UPDATE demo.src SET month = STUFF(month, 5, 0, '-')

    sql> INSERT INTO demo.src VALUES ('2026-09', 1)

'2026-09' sorts before '202606', so the filter finds nothing. Only the warning tells.

    $ scoot run
    warning: dw.demo.dst still holds 3 groups with 3 rows in the periods read that the source no longer has; group replace leaves them
    succeeded: the extract is empty, dw.demo.dst is unchanged in 1.5 s; read month from 2026-06 on; the newest period loaded is 2026-08
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"digits","newest":"2026-08-01","source":"src","reads":"demo.src"}
    the target holds: 202606=1, 202607=1, 202608=1

pipelines/measures.yaml

    source: src
    table: demo.src
    target: demo.dst
    strategy: group_replace
    group_by: [month]
    window:
      column: month
      period: month
      length: 3
      vanished: remove

    $ scoot run
    failed: empty_extract: the extract is empty, though 2026-08 was loaded before and is in the window: with vanished: remove, everything dw.demo.dst holds from 2026-06 on would go
    _scoot.load_state: dw.demo.dst | window | format 1 | {"column":"month","period":"month","written":"digits","newest":"2026-08-01","source":"src","reads":"demo.src"}
