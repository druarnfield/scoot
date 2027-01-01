Run 53124181034, tabular: AMD EPYC 9V74 80-Core Processor                , 4 cores, 16 GB; commit 55159f7e6e09253e118bb9525cbbfd621452f40f.

- ADOMD.NET on .NET 8: .NET 8.0.34; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
- ADOMD.NET on .NET Framework: .NET Framework 4.8.9366.0; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)

## The counted rounds: a process a read, rows dropped

| statement | rows × columns | arm | time, middle (least to most) | over the driver on .NET 8, by round | over scoot 0.3.2, by round | first row | reader's CPU | peak working set | server's CPU | received |
|---|---|---|---|---|---|---|---|---|---|---|
| 1-grid.mdx | 1000000 × 5 | ADOMD.NET on .NET 8 | 10.98 s |  | 0.70 | 1.49 s | 7.84 s | 60 MiB | 10.31 s | 51.9 MiB |
| 1-grid.mdx | 1000000 × 5 | ADOMD.NET on .NET Framework | 14.98 s | 1.36 | 0.95 | 1.48 s | 13.72 s | 37 MiB | 11.03 s | 51.9 MiB |
| 1-grid.mdx | 1000000 × 5 | scoot 0.3.2, text | 15.79 s | 1.44 |  | 1.44 s | 9.78 s | 14 MiB | 16.09 s | 767.6 MiB |
| 1-grid.mdx | 1000000 × 5 | scoot, compressed text | 10.35 s | 0.94 | 0.66 | 1.32 s | 6.05 s | 15 MiB | 11.73 s | 51.9 MiB |
| 1-grid.mdx | 1000000 × 5 | scoot, binary | 7.64 s | 0.70 | 0.48 | 1.40 s | 2.06 s | 14 MiB | 8.03 s | 58.9 MiB |
| 1-grid.mdx | 1000000 × 5 | scoot, compressed binary | 7.13 s | 0.65 | 0.45 | 1.40 s | 5.39 s | 14 MiB | 7.23 s | 14.0 MiB |
| 3-sparse.mdx | 1000000 × 5 | ADOMD.NET on .NET 8 | 10.47 s |  | 0.77 | 4.06 s | 5.52 s | 60 MiB | 10.27 s | 20.2 MiB |
| 3-sparse.mdx | 1000000 × 5 | ADOMD.NET on .NET Framework | 12.06 s | 1.15 | 0.89 | 4.13 s | 8.16 s | 37 MiB | 10.56 s | 20.2 MiB |
| 3-sparse.mdx | 1000000 × 5 | scoot 0.3.2, text | 13.57 s | 1.30 |  | 3.90 s | 2.91 s | 14 MiB | 13.62 s | 484.5 MiB |
| 3-sparse.mdx | 1000000 × 5 | scoot, compressed text | 10.16 s | 0.97 | 0.75 | 3.99 s | 6.08 s | 14 MiB | 10.67 s | 20.2 MiB |
| 3-sparse.mdx | 1000000 × 5 | scoot, binary | 8.51 s | 0.81 | 0.63 | 3.91 s | 2.92 s | 14 MiB | 9.28 s | 33.0 MiB |
| 3-sparse.mdx | 1000000 × 5 | scoot, compressed binary | 8.28 s | 0.79 | 0.61 | 3.94 s | 3.75 s | 14 MiB | 8.30 s | 6.7 MiB |
| 5-fact.dax | 5000000 × 10 | ADOMD.NET on .NET 8 | 53.41 s |  | 1.40 | 0.32 s | 53.48 s | 61 MiB | 28.38 s | 537.2 MiB |
| 5-fact.dax | 5000000 × 10 | ADOMD.NET on .NET Framework | 110.14 s | 2.06 | 2.89 | 0.38 s | 109.92 s | 37 MiB | 28.27 s | 537.2 MiB |
| 5-fact.dax | 5000000 × 10 | scoot 0.3.2, text | 38.16 s | 0.71 |  | 0.22 s | 35.17 s | 15 MiB | 39.88 s | 3608.2 MiB |
| 5-fact.dax | 5000000 × 10 | scoot, compressed text | 27.01 s | 0.51 | 0.71 | 0.21 s | 22.61 s | 15 MiB | 27.23 s | 537.2 MiB |
| 5-fact.dax | 5000000 × 10 | scoot, binary | 12.17 s | 0.23 | 0.32 | 0.23 s | 7.34 s | 15 MiB | 12.42 s | 850.9 MiB |
| 5-fact.dax | 5000000 × 10 | scoot, compressed binary | 9.07 s | 0.17 | 0.24 | 0.22 s | 2.66 s | 15 MiB | 9.16 s | 240.3 MiB |
| 6-wide.dax | 2000000 × 30 | ADOMD.NET on .NET 8 | 64.86 s |  | 1.21 | 0.28 s | 64.94 s | 60 MiB | 42.02 s | 968.4 MiB |
| 6-wide.dax | 2000000 × 30 | ADOMD.NET on .NET Framework | 130.68 s | 2.01 | 2.44 | 0.34 s | 130.55 s | 37 MiB | 41.95 s | 968.4 MiB |
| 6-wide.dax | 2000000 × 30 | scoot 0.3.2, text | 53.60 s | 0.83 |  | 0.17 s | 35.16 s | 15 MiB | 55.31 s | 3887.4 MiB |
| 6-wide.dax | 2000000 × 30 | scoot, compressed text | 39.31 s | 0.61 | 0.73 | 0.18 s | 12.42 s | 15 MiB | 39.81 s | 968.4 MiB |
| 6-wide.dax | 2000000 × 30 | scoot, binary | 19.27 s | 0.30 | 0.36 | 0.17 s | 10.06 s | 15 MiB | 19.50 s | 1088.0 MiB |
| 6-wide.dax | 2000000 × 30 | scoot, compressed binary | 17.08 s | 0.26 | 0.32 | 0.18 s | 9.70 s | 14 MiB | 17.92 s | 436.8 MiB |

## Through the relay, which counts: one read an arm

| statement | arm | to the client | to the server | connections | scoot's own count, received and sent | time through the relay | time direct, middle |
|---|---|---|---|---|---|---|---|
| 1-grid.mdx | ADOMD.NET on .NET 8 | 54388860 | 6064 | 1 |  | 14.16 s | 10.98 s |
| 1-grid.mdx | ADOMD.NET on .NET Framework | 54388856 | 6068 | 1 |  | 17.28 s | 14.98 s |
| 1-grid.mdx | scoot 0.3.2, text | 804935828 | 2584 | 1 | 804935828 and 2584 | 16.78 s | 15.79 s |
| 1-grid.mdx | scoot, compressed text | 54380220 | 2584 | 1 | 54380220 and 2584 | 10.92 s | 10.35 s |
| 1-grid.mdx | scoot, binary | 61725368 | 2584 | 1 | 61725368 and 2584 | 7.83 s | 7.64 s |
| 1-grid.mdx | scoot, compressed binary | 14675208 | 2584 | 1 | 14675208 and 2584 | 7.16 s | 7.13 s |
| 3-sparse.mdx | ADOMD.NET on .NET 8 | 21180108 | 6052 | 1 |  | 13.17 s | 10.47 s |
| 3-sparse.mdx | ADOMD.NET on .NET Framework | 21180104 | 6060 | 1 |  | 13.75 s | 12.06 s |
| 3-sparse.mdx | scoot 0.3.2, text | 507995284 | 2576 | 1 | 507995284 and 2576 | 14.96 s | 13.57 s |
| 3-sparse.mdx | scoot, compressed text | 21171468 | 2576 | 1 | 21171468 and 2576 | 10.25 s | 10.16 s |
| 3-sparse.mdx | scoot, binary | 34606488 | 2576 | 1 | 34606488 and 2576 | 8.81 s | 8.51 s |
| 3-sparse.mdx | scoot, compressed binary | 7026180 | 2576 | 1 | 7026180 and 2576 | 8.37 s | 8.28 s |
| 5-fact.dax | ADOMD.NET on .NET 8 | 563292584 | 5872 | 1 |  | 57.58 s | 53.41 s |
| 5-fact.dax | ADOMD.NET on .NET Framework | 563292588 | 5880 | 1 |  | 111.27 s | 110.14 s |
| 5-fact.dax | scoot 0.3.2, text | 3783461484 | 2388 | 1 | 3783461484 and 2388 | 50.32 s | 38.16 s |
| 5-fact.dax | scoot, compressed text | 563283952 | 2388 | 1 | 563283952 and 2388 | 28.93 s | 27.01 s |
| 5-fact.dax | scoot, binary | 892199204 | 2388 | 1 | 892199204 and 2388 | 13.11 s | 12.17 s |
| 5-fact.dax | scoot, compressed binary | 251965556 | 2388 | 1 | 251965556 and 2388 | 9.89 s | 9.07 s |
| 6-wide.dax | ADOMD.NET on .NET 8 | 1015447700 | 5872 | 1 |  | 68.11 s | 64.86 s |
| 6-wide.dax | ADOMD.NET on .NET Framework | 1015447704 | 5880 | 1 |  | 136.57 s | 130.68 s |
| 6-wide.dax | scoot 0.3.2, text | 4076242220 | 2388 | 1 | 4076242220 and 2388 | 60.34 s | 53.60 s |
| 6-wide.dax | scoot, compressed text | 1015439064 | 2388 | 1 | 1015439064 and 2388 | 43.04 s | 39.31 s |
| 6-wide.dax | scoot, binary | 1140875276 | 2388 | 1 | 1140875276 and 2388 | 20.42 s | 19.27 s |
| 6-wide.dax | scoot, compressed binary | 457971820 | 2388 | 1 | 457971820 and 2388 | 18.80 s | 17.08 s |

## The driver's own settings, on .NET 8, beside the rounds

| statement | setting | reads | time, middle (least to most) | server's CPU | reader's CPU |
|---|---|---|---|---|---|
| 1-grid.mdx | as it comes (the counted rounds) | 1 | 10.98 s | 10.31 s | 7.84 s |
| 1-grid.mdx | `Protocol Format=XML` | 3 | 10.92 (10.82 to 11.13) s | 10.33 (10.25 to 10.48) s | 7.67 (7.62 to 7.81) s |
| 1-grid.mdx | `Transport Compression=None` | 3 | 15.17 (15.07 to 15.24) s | 14.45 (14.42 to 14.58) s | 11.14 (10.75 to 11.50) s |
| 1-grid.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 15.31 (15.01 to 15.44) s | 14.59 (14.34 to 14.86) s | 11.09 (10.94 to 11.44) s |
| 3-sparse.mdx | as it comes (the counted rounds) | 1 | 10.47 s | 10.27 s | 5.52 s |
| 3-sparse.mdx | `Protocol Format=XML` | 3 | 10.51 (10.44 to 10.60) s | 10.27 (10.25 to 10.48) s | 5.38 (5.23 to 5.69) s |
| 3-sparse.mdx | `Transport Compression=None` | 3 | 13.94 (13.89 to 14.43) s | 13.44 (13.19 to 13.80) s | 7.39 (7.31 to 7.89) s |
| 3-sparse.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 14.03 (13.86 to 14.80) s | 13.41 (13.27 to 14.22) s | 7.72 (7.58 to 7.75) s |
| 5-fact.dax | as it comes (the counted rounds) | 1 | 53.41 s | 28.38 s | 53.48 s |
| 5-fact.dax | `Protocol Format=XML` | 1 | 57.28 s | 28.42 s | 57.36 s |
| 5-fact.dax | `Transport Compression=None` | 1 | 72.22 s | 42.31 s | 72.25 s |
| 5-fact.dax | `Protocol Format=XML;Transport Compression=None` | 1 | 70.18 s | 42.38 s | 70.23 s |
| 6-wide.dax | as it comes (the counted rounds) | 1 | 64.86 s | 42.02 s | 64.94 s |
| 6-wide.dax | `Protocol Format=XML` | 1 | 68.27 s | 42.22 s | 67.89 s |
| 6-wide.dax | `Transport Compression=None` | 1 | 81.71 s | 51.03 s | 81.73 s |
| 6-wide.dax | `Protocol Format=XML;Transport Compression=None` | 1 | 79.08 s | 51.97 s | 79.11 s |

## What a fresh process costs the driver

| statement | arm | first read in the process | second read in the same process | around the process, less its own clock (middle of the counted) |
|---|---|---|---|---|
| 1-grid.mdx | ADOMD.NET on .NET 8 | 10.78 s | 10.07 s | 0.15 s |
| 1-grid.mdx | ADOMD.NET on .NET Framework | 15.00 s | 14.54 s | 0.23 s |
| 1-grid.mdx | scoot 0.3.2, text | | | 0.01 s |
| 1-grid.mdx | scoot, compressed text | | | 0.01 s |
| 1-grid.mdx | scoot, binary | | | 0.01 s |
| 1-grid.mdx | scoot, compressed binary | | | 0.01 s |
| 3-sparse.mdx | ADOMD.NET on .NET 8 | 10.49 s | 10.19 s | 0.25 s |
| 3-sparse.mdx | ADOMD.NET on .NET Framework | 12.04 s | 11.83 s | 0.13 s |
| 3-sparse.mdx | scoot 0.3.2, text | | | 0.01 s |
| 3-sparse.mdx | scoot, compressed text | | | 0.01 s |
| 3-sparse.mdx | scoot, binary | | | 0.01 s |
| 3-sparse.mdx | scoot, compressed binary | | | 0.01 s |
| 5-fact.dax | ADOMD.NET on .NET 8 | 53.43 s | 52.88 s | 0.17 s |
| 5-fact.dax | ADOMD.NET on .NET Framework | 110.21 s | 112.08 s | 0.15 s |
| 5-fact.dax | scoot 0.3.2, text | | | 0.01 s |
| 5-fact.dax | scoot, compressed text | | | 0.01 s |
| 5-fact.dax | scoot, binary | | | 0.01 s |
| 5-fact.dax | scoot, compressed binary | | | 0.01 s |
| 6-wide.dax | ADOMD.NET on .NET 8 | 66.85 s | 66.02 s | 0.15 s |
| 6-wide.dax | ADOMD.NET on .NET Framework | 131.65 s | 132.25 s | 0.13 s |
| 6-wide.dax | scoot 0.3.2, text | | | 0.01 s |
| 6-wide.dax | scoot, compressed text | | | 0.01 s |
| 6-wide.dax | scoot, binary | | | 0.01 s |
| 6-wide.dax | scoot, compressed binary | | | 0.01 s |

## What printing an undeclared cell costs the binary reader: compressed binary, three reads each after one not counted, turn about

| statement | not printed | printed | printed over not, by round | reader's CPU, not printed and printed |
|---|---|---|---|---|

## The types the driver handed over, by count of cells (first read)

- 1-grid.mdx, ADOMD.NET on .NET 8: System.Decimal: 1000000, System.Int64: 2000000, System.String: 2000000
- 1-grid.mdx, ADOMD.NET on .NET Framework: System.Decimal: 1000000, System.Int64: 2000000, System.String: 2000000
- 3-sparse.mdx, ADOMD.NET on .NET 8: System.Decimal: 250000, System.Int64: 500000, System.String: 2000000, null: 2250000
- 3-sparse.mdx, ADOMD.NET on .NET Framework: System.Decimal: 250000, System.Int64: 500000, System.String: 2000000, null: 2250000
- 5-fact.dax, ADOMD.NET on .NET 8: System.DateTime: 5000000, System.Decimal: 5000000, System.Double: 5000000, System.Int64: 20000000, System.String: 14500000, null: 500000
- 5-fact.dax, ADOMD.NET on .NET Framework: System.DateTime: 5000000, System.Decimal: 5000000, System.Double: 5000000, System.Int64: 20000000, System.String: 14500000, null: 500000
- 6-wide.dax, ADOMD.NET on .NET 8: System.Boolean: 2000000, System.DateTime: 4000000, System.Decimal: 8000000, System.Double: 12000000, System.Int64: 18000000, System.String: 14396871, null: 1603129
- 6-wide.dax, ADOMD.NET on .NET Framework: System.Boolean: 2000000, System.DateTime: 4000000, System.Decimal: 8000000, System.Double: 12000000, System.Int64: 18000000, System.String: 14396871, null: 1603129
