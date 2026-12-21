# The six control-transaction checks on go-mssqldb

PROTOTYPE, throwaway. For the ticket [Run the six control-transaction checks on go-mssqldb](https://github.com/druarnfield/scoot/issues/184). Nothing here is merged.

- `main.go`: the checks. `go run . checks -server 2019|2017` runs checks 1 to 5; `go run . hold -server 2019|2017 -minutes 60` runs check 6.
- `out-2019.txt`, `out-2017.txt`: what checks 1 to 5 printed. `hold-2019.txt`, `hold-2017.txt`: what check 6 printed.

Run on 21 December 2026 with go-mssqldb v1.12.0 (unpatched, not the fork) and Go 1.27.5, against the compose SQL Server 2019 (15.0.4520.7) and 2017 (14.0.3580.5) on `127.0.0.1`. With timings and session ids removed, the two servers' outputs for checks 1 to 5 are the same line for line. These are correctness checks: the machine was shared, so the times are not measurements.

Checks 1 to 5 make and drop a database named `proto184_ctltx`. Check 6 uses `tempdb`.

See the ticket's resolution comment for what each check showed.
