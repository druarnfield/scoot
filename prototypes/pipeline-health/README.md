# PROTOTYPE: what `status` says about the health of pipelines (#261)

Throwaway, never to be merged. `make prototype-health` rewrites `transcript/` and `ui.html` in a few seconds. To play with it: `go run ./prototypes/pipeline-health -help`.

The history is made up and held in memory: 13 pipelines, 45 nights. No database was used. The history has only the fields of the draft schema of #250 and the additions of #251, but no query was written against that schema. Flag and field names are placeholders.

## Look at

- `ui.html`: a rough dev UI, and the three text layouts side by side.
- `transcript/01` to `03`: plain `status` in three layouts. `04` recent runs. `05` to `09` one pipeline.
- `transcript/10` to `13`: "is this fresh enough?" with exit codes 0, 1, 2 and 1.
- `transcript/20` to `22`: the JSON. `transcript/30`: rules for "the usual", compared.

## What is proposed

1. **Plain `status` puts what needs a look first** (layout C), with a line under each row for each finding, as errors have today. No new column.
2. **JSON:** each pipeline's entry keeps today's fields and gains one, `health`: typed fields for each figure, and `findings`, a list of a code and a message. Codes: `never_run`, `failing`, `stale`, `freshness_unknown`, `running_long`, `slow`, `rows_low`, `rows_high`, `overdue`, `definition_changed`.
3. **The usual** is the lowest to highest of the last 35 successes of the same kind (same strategy, not a full refresh or a reread). A figure is unusual when it is outside that by half again. An unusual run is held aside until 5 are alike, and only then counts as usual. A duration must also be over by a minute.
4. **Too little history** is fewer than 5 earlier successes. One pipeline's view says so; plain `status` stays quiet.
5. **Freshness** is the newest value of the declared column, or the last success where none is declared. The limit is declared (`freshness.within`); the caller may replace it (`--fresh-within`).
6. **`status --check-fresh`** exits 0 when every selected pipeline is fresh, 1 when one is not or cannot be told, 2 when one has no limit at all. Plain `status` still exits 0 whatever it shows.

## What it turned up

- **A plain range learns a fault in one night.** With 0 rows once, 0 is in the range, and the second empty night looks usual. Holding odd runs aside reports it for 5 nights. The price is 4 false alarms a year on a made-up month-end peak, against none.
- **Rules around a median do badly on weekends:** about 105 false alarms a year when weekends load a fifth. The range has none, but there it misses 71% of loads that lost three quarters of their rows.
- **A pipeline where no rows is ordinary** never gets a warning for no rows, under any range rule. Only freshness catches it.
- **A load can succeed for ever and be stale** (`fact_payments`): only a declared column shows it.
- **Nothing shows a pipeline that is no longer run** (`dim_store`), so `overdue` was added: not started for half again as long as its longest gap. This was not in the ticket.
- **Freshness has rules of its own.** Only successful runs count, as a failed one may have measured rows it never loaded. A run that read no rows measured nothing, so the value comes from an earlier run. A date stands for its whole day. A value in the future (9999-12-31) is `freshness_unknown`, which fails the check, and does not look fresh.
- **Freshness needs a time zone.** The column's value has none. Read as UTC, a value from New York looks 5 hours older than it is in winter, and one from east of Greenwich looks newer, so old data can pass. Proposed: `freshness.time_zone`, default UTC, and `status` says which it used.
- **Pruning (#254) can forget freshness.** If every run kept is one that read no rows, the newest value is gone. Pruning would also have to keep the latest success that measured one.
- **The engine version belongs beside the declaration.** `fact_stock` began failing with an unchanged declaration, on the night the engine was upgraded. `runs.engine_version` already holds it.
- **After failures, a load that reads on from a watermark reads more.** `rows_high` is not reported for the first success after a failure.
- **Ages need SQL Server's clock,** which wrote `started_at`, not that of the machine scoot is on.

## Would the same JSON serve a dev UI?

Yes, for looking: `ui.html` reads the three documents and nothing else. It has no usual range for each past run (only for the latest), and it would have to ask again to follow a run.

## Not established

- The rules were compared on made-up row counts only. Real histories may be shaped differently.
- Speed, and which queries and indexes it takes. Nothing was read from a state schema.
- Results of declared checks (#262) are left out. They would be one more finding.
