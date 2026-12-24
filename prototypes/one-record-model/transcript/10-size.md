# How big fingerprints get

SQL Server 2019 in the compose container, rows generated in place. Sizes are the pages SQL Server reports used, and do not depend on the machine. Times are #260's to measure and are not given.

## One million groups, in a table

Measured at 20,000 and 50,000 rows and multiplied up. The two agree to within 3%, which is checked.

| Grouping key | Keyed by project and target on every row | Keyed by the load state row's id |
|---|---|---|
| one date | 310 MB | 90 MB |
| a date and a number | 327 MB | 104 MB |
| a text of 40 | 370 MB | 148 MB |

## The same as one JSON document

Every run that changes one group rewrites all of it.

| Groups | Document |
|---|---|
| 100 | 0.01 MB |
| 1000 | 0.14 MB |
| 10000 | 1.41 MB |
| 100000 | 14.11 MB |

The document of any other kind is under 0.3 KB in these transcripts.
