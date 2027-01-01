Run 53131517475, tabular: AMD EPYC 7763 64-Core Processor                , 4 cores, 16 GB; commit dabb64bde329ddd47baca04f9f828760895b28cc.

- ADOMD.NET on .NET 8: .NET 8.0.34; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
- ADOMD.NET on .NET Framework: .NET Framework 4.8.9366.0; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)

## The counted rounds: a process a read, rows dropped

| statement | rows × columns | arm | time, middle (least to most) | over the driver on .NET 8, by round | over scoot 0.3.2, by round | first row | reader's CPU | peak working set | server's CPU | received |
|---|---|---|---|---|---|---|---|---|---|---|
| bench: 1-grid.mdx | 1000000 × 5 | ADOMD.NET on .NET 8 | 13.99 (13.74 to 14.11) s |  | 0.58 (0.58 to 0.59) | 1.95 s | 10.16 (9.75 to 10.52) s | 60 MiB | 13.41 (13.11 to 13.56) s | 51.9 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | ADOMD.NET on .NET Framework | 20.85 (20.53 to 21.19) s | 1.48 (1.47 to 1.52) | 0.87 (0.85 to 0.88) | 1.98 s | 19.16 (18.83 to 19.39) s | 37 MiB | 14.20 (14.16 to 14.69) s | 51.9 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | scoot 0.3.2, text | 23.94 (23.71 to 24.30) s | 1.73 (1.70 to 1.74) |  | 1.74 s | 13.00 (12.19 to 13.61) s | 14 MiB | 26.42 (25.78 to 26.97) s | 767.6 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | scoot, compressed text | 13.95 (13.86 to 14.38) s | 1.01 (0.98 to 1.03) | 0.58 (0.58 to 0.59) | 1.81 s | 11.59 (11.38 to 11.73) s | 15 MiB | 15.00 (14.38 to 16.61) s | 51.9 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | scoot, binary | 9.64 (9.44 to 9.83) s | 0.69 (0.67 to 0.71) | 0.40 (0.40 to 0.41) | 1.79 s | 4.38 (3.95 to 4.56) s | 14 MiB | 10.19 (9.75 to 11.22) s | 58.9 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | scoot, compressed binary | 8.88 (8.67 to 9.01) s | 0.64 (0.61 to 0.65) | 0.37 (0.36 to 0.37) | 1.82 s | 7.48 (6.27 to 7.94) s | 14 MiB | 9.47 (8.94 to 10.86) s | 14.0 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | ADOMD.NET on .NET 8 | 13.17 (13.14 to 13.42) s |  | 0.67 (0.67 to 0.67) | 5.17 s | 6.83 (6.69 to 7.19) s | 60 MiB | 13.02 (12.94 to 13.17) s | 20.2 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | ADOMD.NET on .NET Framework | 16.56 (16.45 to 16.92) s | 1.26 (1.24 to 1.28) | 0.84 (0.83 to 0.86) | 5.34 s | 11.53 (11.50 to 11.81) s | 37 MiB | 13.70 (13.50 to 14.06) s | 20.2 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | scoot 0.3.2, text | 19.76 (19.68 to 19.89) s | 1.49 (1.48 to 1.50) |  | 5.07 s | 7.27 (7.22 to 7.56) s | 14 MiB | 20.97 (20.75 to 21.16) s | 484.5 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | scoot, compressed text | 13.43 (13.15 to 13.47) s | 1.01 (1.00 to 1.02) | 0.68 (0.67 to 0.68) | 5.08 s | 8.08 (6.77 to 8.59) s | 15 MiB | 14.28 (13.39 to 14.81) s | 20.2 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | scoot, binary | 10.95 (10.87 to 10.96) s | 0.83 (0.82 to 0.83) | 0.55 (0.55 to 0.56) | 5.12 s | 3.70 (3.48 to 4.25) s | 14 MiB | 11.80 (11.61 to 12.47) s | 33.0 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | scoot, compressed binary | 10.42 (10.21 to 10.48) s | 0.78 (0.78 to 0.80) | 0.53 (0.52 to 0.53) | 5.11 s | 4.03 (3.97 to 4.84) s | 14 MiB | 10.70 (10.33 to 11.55) s | 6.7 MiB |
| bench: 5-fact.dax | 5000000 × 10 | ADOMD.NET on .NET 8 | 71.31 (70.65 to 74.41) s |  | 1.24 (1.22 to 1.26) | 0.41 s | 71.38 (70.72 to 74.50) s | 61 MiB | 37.30 (37.12 to 37.70) s | 537.2 MiB |
| bench: 5-fact.dax | 5000000 × 10 | ADOMD.NET on .NET Framework | 154.30 (153.35 to 156.05) s | 2.16 (2.10 to 2.17) | 2.66 (2.65 to 2.68) | 0.48 s | 154.11 (153.06 to 155.81) s | 37 MiB | 36.64 (36.52 to 36.67) s | 537.2 MiB |
| bench: 5-fact.dax | 5000000 × 10 | scoot 0.3.2, text | 57.69 (57.66 to 58.83) s | 0.81 (0.79 to 0.82) |  | 0.28 s | 51.58 (51.33 to 53.39) s | 15 MiB | 61.81 (61.78 to 63.03) s | 3608.2 MiB |
| bench: 5-fact.dax | 5000000 × 10 | scoot, compressed text | 38.41 (38.12 to 38.61) s | 0.54 (0.51 to 0.54) | 0.67 (0.65 to 0.67) | 0.28 s | 21.14 (20.48 to 21.98) s | 15 MiB | 39.66 (39.64 to 40.11) s | 537.2 MiB |
| bench: 5-fact.dax | 5000000 × 10 | scoot, binary | 16.22 (16.07 to 16.31) s | 0.23 (0.22 to 0.23) | 0.28 (0.28 to 0.28) | 0.28 s | 12.41 (12.38 to 12.89) s | 15 MiB | 17.47 (17.47 to 17.55) s | 850.9 MiB |
| bench: 5-fact.dax | 5000000 × 10 | scoot, compressed binary | 11.50 (11.48 to 11.58) s | 0.16 (0.15 to 0.16) | 0.20 (0.20 to 0.20) | 0.28 s | 7.62 (7.55 to 7.75) s | 15 MiB | 12.02 (11.97 to 12.09) s | 240.3 MiB |
| bench: 6-wide.dax | 2000000 × 30 | ADOMD.NET on .NET 8 | 87.66 (86.35 to 90.70) s |  | 1.18 (1.18 to 1.19) | 0.36 s | 87.94 (86.52 to 90.38) s | 62 MiB | 52.06 (51.67 to 52.64) s | 968.4 MiB |
| bench: 6-wide.dax | 2000000 × 30 | ADOMD.NET on .NET Framework | 182.15 (181.95 to 183.89) s | 2.08 (2.03 to 2.11) | 2.47 (2.40 to 2.49) | 0.42 s | 181.95 (181.70 to 183.66) s | 37 MiB | 52.61 (51.91 to 52.72) s | 968.4 MiB |
| bench: 6-wide.dax | 2000000 × 30 | scoot 0.3.2, text | 73.68 (73.13 to 76.61) s | 0.84 (0.84 to 0.85) |  | 0.22 s | 55.80 (55.22 to 57.06) s | 15 MiB | 78.38 (78.16 to 81.84) s | 3887.4 MiB |
| bench: 6-wide.dax | 2000000 × 30 | scoot, compressed text | 50.28 (50.26 to 51.85) s | 0.57 (0.57 to 0.58) | 0.68 (0.68 to 0.69) | 0.22 s | 35.44 (34.52 to 35.94) s | 15 MiB | 52.00 (51.92 to 54.75) s | 968.4 MiB |
| bench: 6-wide.dax | 2000000 × 30 | scoot, binary | 25.32 (24.58 to 25.59) s | 0.29 (0.27 to 0.30) | 0.34 (0.32 to 0.35) | 0.22 s | 9.80 (8.89 to 10.42) s | 14 MiB | 25.80 (25.16 to 26.16) s | 1088.0 MiB |
| bench: 6-wide.dax | 2000000 × 30 | scoot, compressed binary | 19.55 (19.10 to 19.68) s | 0.22 (0.21 to 0.23) | 0.27 (0.25 to 0.27) | 0.22 s | 16.27 (15.72 to 16.30) s | 14 MiB | 20.83 (20.70 to 21.25) s | 436.8 MiB |

## Through the relay, which counts: one read an arm

| statement | arm | to the client | to the server | connections | scoot's own count, received and sent | time through the relay | time direct, middle |
|---|---|---|---|---|---|---|---|
| bench: 1-grid.mdx | ADOMD.NET on .NET 8 | 54388856 | 6064 | 1 |  | 19.23 s | 13.99 s |
| bench: 1-grid.mdx | ADOMD.NET on .NET Framework | 54388856 | 6068 | 1 |  | 22.62 s | 20.85 s |
| bench: 1-grid.mdx | scoot 0.3.2, text | 804935828 | 2584 | 1 | 804935828 and 2584 | 26.23 s | 23.94 s |
| bench: 1-grid.mdx | scoot, compressed text | 54380224 | 2584 | 1 | 54380224 and 2584 | 15.46 s | 13.95 s |
| bench: 1-grid.mdx | scoot, binary | 61725368 | 2584 | 1 | 61725368 and 2584 | 10.34 s | 9.64 s |
| bench: 1-grid.mdx | scoot, compressed binary | 14675208 | 2584 | 1 | 14675208 and 2584 | 9.05 s | 8.88 s |
| bench: 3-sparse.mdx | ADOMD.NET on .NET 8 | 21180104 | 6052 | 1 |  | 16.48 s | 13.17 s |
| bench: 3-sparse.mdx | ADOMD.NET on .NET Framework | 21180104 | 6060 | 1 |  | 18.59 s | 16.56 s |
| bench: 3-sparse.mdx | scoot 0.3.2, text | 507995284 | 2576 | 1 | 507995284 and 2576 | 21.31 s | 19.76 s |
| bench: 3-sparse.mdx | scoot, compressed text | 21171468 | 2576 | 1 | 21171468 and 2576 | 14.23 s | 13.43 s |
| bench: 3-sparse.mdx | scoot, binary | 34606488 | 2576 | 1 | 34606488 and 2576 | 11.19 s | 10.95 s |
| bench: 3-sparse.mdx | scoot, compressed binary | 7026180 | 2576 | 1 | 7026180 and 2576 | 10.62 s | 10.42 s |
| bench: 5-fact.dax | ADOMD.NET on .NET 8 | 563292584 | 5872 | 1 |  | 79.90 s | 71.31 s |
| bench: 5-fact.dax | ADOMD.NET on .NET Framework | 563292584 | 5880 | 1 |  | 156.24 s | 154.30 s |
| bench: 5-fact.dax | scoot 0.3.2, text | 3783461484 | 2388 | 1 | 3783461484 and 2388 | 80.84 s | 57.69 s |
| bench: 5-fact.dax | scoot, compressed text | 563283948 | 2388 | 1 | 563283948 and 2388 | 42.85 s | 38.41 s |
| bench: 5-fact.dax | scoot, binary | 892199204 | 2388 | 1 | 892199204 and 2388 | 20.07 s | 16.22 s |
| bench: 5-fact.dax | scoot, compressed binary | 251965556 | 2388 | 1 | 251965556 and 2388 | 13.92 s | 11.50 s |
| bench: 6-wide.dax | ADOMD.NET on .NET 8 | 1015447700 | 5872 | 1 |  | 91.55 s | 87.66 s |
| bench: 6-wide.dax | ADOMD.NET on .NET Framework | 1015447700 | 5880 | 1 |  | 188.47 s | 182.15 s |
| bench: 6-wide.dax | scoot 0.3.2, text | 4076242220 | 2388 | 1 | 4076242220 and 2388 | 91.85 s | 73.68 s |
| bench: 6-wide.dax | scoot, compressed text | 1015439068 | 2388 | 1 | 1015439068 and 2388 | 58.62 s | 50.28 s |
| bench: 6-wide.dax | scoot, binary | 1140875276 | 2388 | 1 | 1140875276 and 2388 | 27.74 s | 25.32 s |
| bench: 6-wide.dax | scoot, compressed binary | 457971820 | 2388 | 1 | 457971820 and 2388 | 22.17 s | 19.55 s |

## The driver's own settings, on .NET 8, beside the rounds

| statement | setting | reads | time, middle (least to most) | server's CPU | reader's CPU |
|---|---|---|---|---|---|
| bench: 1-grid.mdx | as it comes (the counted rounds) | 5 | 13.99 (13.74 to 14.11) s | 13.41 (13.11 to 13.56) s | 10.16 (9.75 to 10.52) s |
| bench: 1-grid.mdx | `Protocol Format=XML` | 3 | 14.11 (14.06 to 14.16) s | 13.58 (13.58 to 13.58) s | 9.94 (9.66 to 10.08) s |
| bench: 1-grid.mdx | `Transport Compression=None` | 3 | 19.65 (19.49 to 19.98) s | 19.36 (19.30 to 19.92) s | 16.91 (16.89 to 16.98) s |
| bench: 1-grid.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 19.61 (19.44 to 19.68) s | 19.56 (19.17 to 19.64) s | 16.81 (16.73 to 16.95) s |
| bench: 3-sparse.mdx | as it comes (the counted rounds) | 5 | 13.17 (13.14 to 13.42) s | 13.02 (12.94 to 13.17) s | 6.83 (6.69 to 7.19) s |
| bench: 3-sparse.mdx | `Protocol Format=XML` | 3 | 13.28 (13.21 to 13.52) s | 13.08 (13.02 to 13.36) s | 6.77 (6.69 to 6.88) s |
| bench: 3-sparse.mdx | `Transport Compression=None` | 3 | 19.39 (19.24 to 19.50) s | 18.98 (18.78 to 19.11) s | 10.20 (9.95 to 10.20) s |
| bench: 3-sparse.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 19.30 (19.24 to 19.47) s | 19.02 (18.88 to 19.20) s | 10.28 (10.25 to 10.41) s |
| bench: 5-fact.dax | as it comes (the counted rounds) | 3 | 71.31 (70.65 to 74.41) s | 37.30 (37.12 to 37.70) s | 71.38 (70.72 to 74.50) s |
| bench: 5-fact.dax | `Protocol Format=XML` | 1 | 72.93 s | 37.47 s | 73.00 s |
| bench: 5-fact.dax | `Transport Compression=None` | 1 | 94.88 s | 62.62 s | 94.92 s |
| bench: 5-fact.dax | `Protocol Format=XML;Transport Compression=None` | 1 | 93.53 s | 63.06 s | 93.61 s |
| bench: 6-wide.dax | as it comes (the counted rounds) | 3 | 87.66 (86.35 to 90.70) s | 52.06 (51.67 to 52.64) s | 87.94 (86.52 to 90.38) s |
| bench: 6-wide.dax | `Protocol Format=XML` | 1 | 91.11 s | 52.08 s | 91.36 s |
| bench: 6-wide.dax | `Transport Compression=None` | 1 | 107.15 s | 74.27 s | 107.38 s |
| bench: 6-wide.dax | `Protocol Format=XML;Transport Compression=None` | 1 | 106.17 s | 74.44 s | 106.39 s |

## What a fresh process costs the driver

| statement | arm | first read in the process | second read in the same process | around the process, less its own clock (middle of the counted) |
|---|---|---|---|---|
| bench: 1-grid.mdx | ADOMD.NET on .NET 8 | 14.18 s | 13.09 s | 0.19 s |
| bench: 1-grid.mdx | ADOMD.NET on .NET Framework | 20.83 s | 21.18 s | 0.18 s |
| bench: 1-grid.mdx | scoot 0.3.2, text | | | 0.01 s |
| bench: 1-grid.mdx | scoot, compressed text | | | 0.01 s |
| bench: 1-grid.mdx | scoot, binary | | | 0.01 s |
| bench: 1-grid.mdx | scoot, compressed binary | | | 0.01 s |
| bench: 3-sparse.mdx | ADOMD.NET on .NET 8 | 13.12 s | 12.71 s | 0.19 s |
| bench: 3-sparse.mdx | ADOMD.NET on .NET Framework | 16.62 s | 16.46 s | 0.18 s |
| bench: 3-sparse.mdx | scoot 0.3.2, text | | | 0.01 s |
| bench: 3-sparse.mdx | scoot, compressed text | | | 0.02 s |
| bench: 3-sparse.mdx | scoot, binary | | | 0.01 s |
| bench: 3-sparse.mdx | scoot, compressed binary | | | 0.01 s |
| bench: 5-fact.dax | ADOMD.NET on .NET 8 | 71.28 s | 70.52 s | 0.19 s |
| bench: 5-fact.dax | ADOMD.NET on .NET Framework | 156.26 s | 156.58 s | 0.16 s |
| bench: 5-fact.dax | scoot 0.3.2, text | | | 0.01 s |
| bench: 5-fact.dax | scoot, compressed text | | | 0.01 s |
| bench: 5-fact.dax | scoot, binary | | | 0.01 s |
| bench: 5-fact.dax | scoot, compressed binary | | | 0.01 s |
| bench: 6-wide.dax | ADOMD.NET on .NET 8 | 86.93 s | 85.50 s | 0.19 s |
| bench: 6-wide.dax | ADOMD.NET on .NET Framework | 184.08 s | 181.74 s | 0.16 s |
| bench: 6-wide.dax | scoot 0.3.2, text | | | 0.01 s |
| bench: 6-wide.dax | scoot, compressed text | | | 0.01 s |
| bench: 6-wide.dax | scoot, binary | | | 0.01 s |
| bench: 6-wide.dax | scoot, compressed binary | | | 0.01 s |

## What printing an undeclared cell costs the binary reader: compressed binary, three reads each after one not counted, turn about

| statement | not printed | printed | printed over not, by round | reader's CPU, not printed and printed |
|---|---|---|---|---|
| bench: 1-grid.mdx | 8.82 (8.80 to 8.88) s | 8.84 (8.76 to 8.86) s | 1.00 (0.99 to 1.00) | 8.58 s and 8.78 s |
| bench: 3-sparse.mdx | 10.44 (10.40 to 10.51) s | 10.46 (10.33 to 10.51) s | 1.01 (0.98 to 1.01) | 4.36 s and 4.02 s |

## Properties scoot does not send today: three reads after one not counted

| statement | arm | property | time, middle (least to most) | server's CPU | received by scoot's sockets | rows |
|---|---|---|---|---|---|---|
| bench: 1-grid.mdx | scoot, compressed text | none | 14.08 (13.87 to 14.08) s | 15.23 (15.02 to 15.36) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed text | Content | 14.11 (13.86 to 14.15) s | 15.31 (14.83 to 15.47) s | 54380224 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed text | the three activity IDs | 13.86 (13.83 to 14.04) s | 14.80 (14.30 to 15.06) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed binary | none | 8.87 (8.85 to 8.91) s | 9.39 (9.12 to 9.69) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed binary | Content | 8.80 (8.71 to 8.86) s | 9.61 (9.09 to 9.64) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed binary | the three activity IDs | 8.83 (8.68 to 8.86) s | 9.16 (8.89 to 9.44) s | 14675208 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed text | none | 13.37 (13.35 to 13.38) s | 13.73 (13.59 to 13.81) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed text | Content | 13.36 (13.32 to 13.38) s | 13.92 (13.61 to 13.95) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed text | the three activity IDs | 13.45 (13.33 to 13.48) s | 14.17 (14.08 to 14.48) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed binary | none | 10.39 (10.38 to 10.98) s | 10.56 (10.53 to 11.09) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed binary | Content | 10.41 (10.36 to 10.47) s | 10.56 (10.56 to 10.58) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed binary | the three activity IDs | 10.40 (10.39 to 10.42) s | 10.59 (10.48 to 10.81) s | 7026180 | 1000000 |

## The types the driver handed over, by count of cells (first read)

- bench: 1-grid.mdx, ADOMD.NET on .NET 8: System.Decimal: 1000000, System.Int64: 2000000, System.String: 2000000
- bench: 1-grid.mdx, ADOMD.NET on .NET Framework: System.Decimal: 1000000, System.Int64: 2000000, System.String: 2000000
- bench: 3-sparse.mdx, ADOMD.NET on .NET 8: System.Decimal: 250000, System.Int64: 500000, System.String: 2000000, null: 2250000
- bench: 3-sparse.mdx, ADOMD.NET on .NET Framework: System.Decimal: 250000, System.Int64: 500000, System.String: 2000000, null: 2250000
- bench: 5-fact.dax, ADOMD.NET on .NET 8: System.DateTime: 5000000, System.Decimal: 5000000, System.Double: 5000000, System.Int64: 20000000, System.String: 14500000, null: 500000
- bench: 5-fact.dax, ADOMD.NET on .NET Framework: System.DateTime: 5000000, System.Decimal: 5000000, System.Double: 5000000, System.Int64: 20000000, System.String: 14500000, null: 500000
- bench: 6-wide.dax, ADOMD.NET on .NET 8: System.Boolean: 2000000, System.DateTime: 4000000, System.Decimal: 8000000, System.Double: 12000000, System.Int64: 18000000, System.String: 14396871, null: 1603129
- bench: 6-wide.dax, ADOMD.NET on .NET Framework: System.Boolean: 2000000, System.DateTime: 4000000, System.Decimal: 8000000, System.Double: 12000000, System.Int64: 18000000, System.String: 14396871, null: 1603129
