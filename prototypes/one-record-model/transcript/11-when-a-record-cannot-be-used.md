# What a run does when a record cannot be used, by kind and strategy

Collected from #248, #249, #252, #258, #259 and #260; nothing here is run. "Reads all" is one read of everything, with a warning, loading nothing twice.

| Load state | Missing | Settings changed | No longer declared | Damaged |
|---|---|---|---|---|
| Strategy, grouping, merge key | not a managed target | stop | - | stop |
| Watermark, append | stop | stop | stop | stop |
| Watermark, merge | reads all | reads all | reads all, removed | stop, if #251 gives a way to forget it |
| Newest period, group replace | reads all | reads all | reads all, removed | **#259: reads all. #249: stop** |
| Fingerprints, group replace | rewrites all | rewrites all | removed | **#260: rewrites all. #249: stop** |
| Files loaded, append (sketch) | stop | open | stop | stop |

Two things show here. Whether carrying on is safe depends on the kind **and the strategy**, not on the kind alone, as rule 5 of #248 has it. And the two cells in bold are answered differently by two tickets.

A full refresh reads none of it and replaces all of it, so it is a way out of every cell (#248, rule 3), damage included.
