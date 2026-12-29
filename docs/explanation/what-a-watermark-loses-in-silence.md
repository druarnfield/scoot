# What a watermark loses in silence

For the person about to declare a watermark: the rows a merge past one does not load, and says nothing of. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

- **A late row.** One that appears at the source with a value below the watermark is not read by an ordinary run, for instance because its transaction was long open. An [overlap](../reference/watermark.md#catch-late-rows-with-an-overlap) catches those that are not later than it, and a [sweep](../reference/sweep.md) the others.
- **A change that does not move the column.** Scoot never sees it.
- **With a `rowversion`, any row that commits late.** SQL Server gives the value when the row is written and not when it is committed, so a row committed after a later one was read is behind the watermark. A `rowversion` takes no overlap, but a [sweep](../reference/sweep.md) finds such a row.
- **With a number, every row below one that is far too large.** A date far ahead is passed over; a number cannot be told from a good one. A single row numbered 999999999 becomes the watermark and hides every later row below it. The closing line and `plan` show the value. To repair it, correct the row at the source and then run once with `--reread`.
