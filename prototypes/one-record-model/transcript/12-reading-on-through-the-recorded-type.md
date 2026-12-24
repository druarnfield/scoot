# Reading on through the recorded source type

Transcript 05 has one change that loads a row twice: `datetime` to `datetime2(6)`. The record holds the value cut to six digits, below the row it came from. If the record also holds the type `datetime`, the next run can take the value back through it. Every one of the 300 `datetime` values in a second is tried, as the newest row, against the column altered to each precision.

| Column becomes | Read as today: newest row read again | Read through `datetime`: newest row read again | Lands past the newest row, so could miss one |
|---|---|---|---|
| `datetime2(3)` | 0 of 300 | 0 | 0 |
| `datetime2(4)` | 0 of 300 | 0 | 0 |
| `datetime2(5)` | 0 of 300 | 0 | 0 |
| `datetime2(6)` | 100 of 300 | 0 | 0 |
| `datetime2(7)` | 0 of 300 | 0 | 0 |

So with the exact type recorded, a run can carry on and be right. A record of format 1 has no type, and reads on as today.
