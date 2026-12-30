# What a watermark loses in silence

For the person about to declare a watermark: the rows a merge past one doesn't load and says nothing of, why scoot can't see them, and what catches each kind.

Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

A **watermark** makes a merge cheap. Scoot records the greatest value of one column among the rows it read, and the next run reads only from that value on. On one measured target of ten million rows, a run that changed one row in a thousand took 3 to 5 seconds as a merge and 44 to 65 as `full`: [Choosing a strategy](choosing-a-strategy.md#when-merge-is-worth-it-and-which-indexes-to-have) has the figures and where they were measured.

The price is a bet. A watermark bets that every new or changed row shows up at the source with a value at or above the one already recorded. Where the bet fails, the row is below the watermark, no ordinary run reads it, and nothing fails and nothing warns. That is the meaning of "in silence": the run succeeds, and the target is short of a row.

There are four ways to lose the bet.

## A row that arrives late

A **late row** appears at the source with a value below the watermark. The usual cause is a long transaction: it stamps a row at ten o'clock, a run reads the source at eleven and records eleven as the watermark, and the transaction commits at noon. The row is now in the source, dated an hour before the watermark.

An **overlap** is the cheap answer. Each extract starts that far below the watermark, so the next run finds the row. The rows in the overlap that the target already holds are read again, which loads nothing twice, because a merge replaces a row by its key. So the price of a long overlap is only the rows read again, and it is worth giving one longer than the longest transaction that writes to the source, with room to spare.

An overlap is still a bet, with better odds. A row later than the overlap is lost as before. Scoot helps you set it: the pipeline's closing line of each run says how late its rows were, and a run warns when the furthest was over three quarters of the overlap, since others may have been later still.

A **sweep** is the answer that doesn't bet. A run with `--sweep` compares the key and the watermark column of every source row with the target, and reads again what is missing or different, however old. It costs a read of two or three columns of every row, so it suits a schedule such as weekly, and once after an outage at the source. [Choosing a strategy](choosing-a-strategy.md#when-a-sweep-is-worth-it-and-which-index-serves-it) has what it took on measured targets.

## A change that doesn't move the column

If a row changes at the source and its watermark column stays as it was, scoot never sees the change. No overlap catches it, and a sweep doesn't either: a sweep compares only the key and the watermark column, so two rows that agree in both are taken for the same row, whatever their other columns hold.

This one is for the source to put right. Name a column that rises whenever a row changes, and have the source move it on every change. Where the source doesn't, only a reread or a full refresh loads the change: a reread compares nothing and replaces every row it reads, and a full refresh discards the target's rows and loads them all again.

## With a `rowversion`, any row that commits late

A `rowversion` looks like the perfect watermark, since SQL Server moves it by itself on every change. But SQL Server gives the value when the row is written and not when it is committed. A row committed after a later one was read is behind the watermark, exactly as a late row is.

A `rowversion` takes no overlap, so the cheap answer isn't there. A sweep finds such a row.

## With a number, one row that is far too large

Scoot protects a date from this mistake: a row dated more than a day ahead is never the watermark, so one date typed as 2062 hides nothing. It can't do the same for a number, because a number far too large can't be told from a good one.

So a single row numbered 999999999 becomes the watermark, and hides every later row below it. The pipeline's closing line of a run and `scoot plan` both show the watermark's value, which is where you would notice. The repair is at the source first, and then [a reread](../reference/reread.md).

## Why scoot doesn't close these gaps itself

Each gap could be closed by reading every row on every run, and that is what a merge with no watermark does. A watermark is the choice not to. Scoot's part is to make the choice an informed one: it counts late rows, warns when the overlap looks short, and has a sweep and a reread for the rows that got past.

It also keeps the watermark honest in the ways it can. The value belongs to the target, only a run that succeeds moves it, and it is written in the commit that changes the target. A failed run can't leave a watermark that claims rows the target doesn't hold.

A pipeline that reads data files has none of these gaps, because nothing there reads on from a watermark. The list of loaded files limits what is read, and a declared watermark column says only how old a row is: [How scoot knows a data file](how-scoot-knows-a-data-file.md).

## Related

- [A watermark and its overlap](../reference/watermark.md): the types a watermark takes, how an overlap is written and what each run says of late rows.
- [A sweep](../reference/sweep.md): what it compares, what it reads again and what it can't see.
- [Find and load the rows a merge missed](../how-to/find-and-load-the-rows-a-merge-missed.md): a wider overlap for one run, a sweep, and a reread.
- [Every strategy fills a load table first](../adr/0004-every-strategy-fills-a-load-table-first.md): the decision record that says how a merge and a sweep reach the target.
