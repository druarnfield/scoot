Run 53130145090, tabular: AMD EPYC 9V74 80-Core Processor                , 4 cores, 16 GB; commit 8b197cb50ad38f1f4c03f8179ef223847c58e01c.

- ADOMD.NET on .NET 8: .NET 8.0.34; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
- ADOMD.NET on .NET Framework: .NET Framework 4.8.9366.0; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)

## The counted rounds: a process a read, rows dropped

| statement | rows × columns | arm | time, middle (least to most) | over the driver on .NET 8, by round | over scoot 0.3.2, by round | first row | reader's CPU | peak working set | server's CPU | received |
|---|---|---|---|---|---|---|---|---|---|---|
| bench: 1-grid.mdx | 1000000 × 5 | ADOMD.NET on .NET 8 | 11.30 (10.94 to 12.26) s |  | 0.70 (0.68 to 0.78) | 1.64 s | 7.88 (7.80 to 8.58) s | 60 MiB | 10.62 (10.30 to 11.53) s | 51.9 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | ADOMD.NET on .NET Framework | 14.71 (14.54 to 15.03) s | 1.31 (1.19 to 1.37) | 0.92 (0.91 to 0.93) | 1.67 s | 13.27 (13.19 to 13.59) s | 37 MiB | 11.00 (10.89 to 11.52) s | 51.9 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | scoot 0.3.2, text | 16.03 (15.76 to 16.13) s | 1.42 (1.29 to 1.47) |  | 1.41 s | 10.11 (9.86 to 10.61) s | 14 MiB | 16.38 (16.05 to 16.58) s | 767.6 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | scoot, compressed text | 10.43 (10.38 to 10.58) s | 0.93 (0.86 to 0.95) | 0.65 (0.64 to 0.67) | 1.51 s | 6.00 (5.92 to 6.30) s | 15 MiB | 11.45 (11.12 to 11.98) s | 51.9 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | scoot, binary | 7.57 (7.52 to 7.71) s | 0.68 (0.62 to 0.69) | 0.47 (0.47 to 0.48) | 1.40 s | 2.27 (1.97 to 2.36) s | 14 MiB | 8.00 (7.77 to 8.28) s | 58.9 MiB |
| bench: 1-grid.mdx | 1000000 × 5 | scoot, compressed binary | 7.06 (6.98 to 7.30) s | 0.64 (0.57 to 0.65) | 0.45 (0.44 to 0.45) | 1.44 s | 5.25 (4.62 to 6.00) s | 14 MiB | 7.30 (7.03 to 7.50) s | 14.0 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | ADOMD.NET on .NET 8 | 10.46 (10.29 to 10.67) s |  | 0.76 (0.75 to 0.78) | 4.03 s | 5.36 (5.25 to 5.38) s | 60 MiB | 10.31 (10.16 to 10.52) s | 20.2 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | ADOMD.NET on .NET Framework | 11.93 (11.74 to 12.14) s | 1.15 (1.10 to 1.16) | 0.87 (0.85 to 0.88) | 4.09 s | 8.08 (7.89 to 8.22) s | 37 MiB | 10.72 (10.53 to 10.88) s | 20.2 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | scoot 0.3.2, text | 13.69 (13.64 to 13.81) s | 1.31 (1.29 to 1.33) |  | 3.92 s | 2.84 (2.39 to 3.33) s | 14 MiB | 13.77 (13.72 to 13.86) s | 484.5 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | scoot, compressed text | 10.16 (10.10 to 10.23) s | 0.97 (0.95 to 0.99) | 0.74 (0.73 to 0.75) | 3.98 s | 5.73 (5.08 to 6.98) s | 15 MiB | 11.30 (10.84 to 11.66) s | 20.2 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | scoot, binary | 8.51 (8.44 to 8.60) s | 0.81 (0.79 to 0.83) | 0.62 (0.61 to 0.63) | 3.93 s | 2.78 (2.56 to 3.52) s | 14 MiB | 8.84 (8.70 to 9.02) s | 33.0 MiB |
| bench: 3-sparse.mdx | 1000000 × 5 | scoot, compressed binary | 8.22 (8.13 to 8.29) s | 0.78 (0.78 to 0.80) | 0.60 (0.60 to 0.60) | 3.93 s | 3.36 (3.17 to 3.50) s | 14 MiB | 8.39 (8.14 to 8.47) s | 6.7 MiB |
| bench: 5-fact.dax | 5000000 × 10 | ADOMD.NET on .NET 8 | 53.54 (53.29 to 56.19) s |  | 1.38 (1.35 to 1.47) | 0.32 s | 53.59 (53.34 to 56.22) s | 61 MiB | 28.62 (28.42 to 28.77) s | 537.2 MiB |
| bench: 5-fact.dax | 5000000 × 10 | ADOMD.NET on .NET Framework | 105.80 (105.60 to 105.89) s | 1.98 (1.88 to 1.99) | 2.74 (2.67 to 2.76) | 0.39 s | 105.61 (105.41 to 105.69) s | 37 MiB | 28.77 (28.33 to 28.81) s | 537.2 MiB |
| bench: 5-fact.dax | 5000000 × 10 | scoot 0.3.2, text | 38.64 (38.27 to 39.65) s | 0.73 (0.68 to 0.74) |  | 0.22 s | 35.73 (34.73 to 35.89) s | 15 MiB | 40.02 (39.66 to 41.39) s | 3608.2 MiB |
| bench: 5-fact.dax | 5000000 × 10 | scoot, compressed text | 27.21 (26.95 to 27.33) s | 0.51 (0.48 to 0.51) | 0.70 (0.69 to 0.70) | 0.22 s | 22.72 (22.64 to 23.05) s | 15 MiB | 27.38 (27.12 to 27.50) s | 537.2 MiB |
| bench: 5-fact.dax | 5000000 × 10 | scoot, binary | 12.13 (12.00 to 12.15) s | 0.23 (0.22 to 0.23) | 0.31 (0.31 to 0.32) | 0.22 s | 6.72 (6.25 to 7.00) s | 14 MiB | 12.28 (12.22 to 12.45) s | 850.9 MiB |
| bench: 5-fact.dax | 5000000 × 10 | scoot, compressed binary | 9.06 (8.96 to 9.06) s | 0.17 (0.16 to 0.17) | 0.23 (0.23 to 0.24) | 0.22 s | 2.64 (2.38 to 2.81) s | 15 MiB | 9.14 (9.06 to 9.17) s | 240.3 MiB |
| bench: 6-wide.dax | 2000000 × 30 | ADOMD.NET on .NET 8 | 69.18 (64.28 to 72.02) s |  | 1.28 (1.19 to 1.32) | 0.29 s | 69.23 (64.31 to 72.08) s | 60 MiB | 42.22 (42.11 to 42.86) s | 968.4 MiB |
| bench: 6-wide.dax | 2000000 × 30 | ADOMD.NET on .NET Framework | 126.72 (126.67 to 127.58) s | 1.83 (1.77 to 1.97) | 2.34 (2.34 to 2.35) | 0.35 s | 126.56 (126.55 to 127.42) s | 37 MiB | 42.50 (42.31 to 43.03) s | 968.4 MiB |
| bench: 6-wide.dax | 2000000 × 30 | scoot 0.3.2, text | 54.08 (53.94 to 54.43) s | 0.78 (0.76 to 0.84) |  | 0.18 s | 36.80 (36.72 to 36.94) s | 14 MiB | 55.39 (55.39 to 55.42) s | 3887.4 MiB |
| bench: 6-wide.dax | 2000000 × 30 | scoot, compressed text | 39.83 (39.32 to 40.25) s | 0.58 (0.55 to 0.62) | 0.74 (0.72 to 0.75) | 0.18 s | 11.83 (11.14 to 14.30) s | 15 MiB | 40.36 (39.89 to 40.77) s | 968.4 MiB |
| bench: 6-wide.dax | 2000000 × 30 | scoot, binary | 19.70 (18.85 to 19.72) s | 0.28 (0.26 to 0.31) | 0.36 (0.35 to 0.37) | 0.17 s | 10.67 (7.84 to 11.25) s | 14 MiB | 19.91 (18.98 to 20.08) s | 1088.0 MiB |
| bench: 6-wide.dax | 2000000 × 30 | scoot, compressed binary | 17.00 (16.42 to 17.25) s | 0.25 (0.24 to 0.26) | 0.32 (0.30 to 0.32) | 0.18 s | 9.97 (8.94 to 12.02) s | 14 MiB | 18.08 (17.22 to 18.34) s | 436.8 MiB |

## Through the relay, which counts: one read an arm

| statement | arm | to the client | to the server | connections | scoot's own count, received and sent | time through the relay | time direct, middle |
|---|---|---|---|---|---|---|---|
| bench: 1-grid.mdx | ADOMD.NET on .NET 8 | 54388856 | 6064 | 1 |  | 14.48 s | 11.30 s |
| bench: 1-grid.mdx | ADOMD.NET on .NET Framework | 54388856 | 6068 | 1 |  | 17.06 s | 14.71 s |
| bench: 1-grid.mdx | scoot 0.3.2, text | 804935828 | 2584 | 1 | 804935828 and 2584 | 16.62 s | 16.03 s |
| bench: 1-grid.mdx | scoot, compressed text | 54380220 | 2584 | 1 | 54380220 and 2584 | 10.89 s | 10.43 s |
| bench: 1-grid.mdx | scoot, binary | 61725368 | 2584 | 1 | 61725368 and 2584 | 7.80 s | 7.57 s |
| bench: 1-grid.mdx | scoot, compressed binary | 14675208 | 2584 | 1 | 14675208 and 2584 | 7.09 s | 7.06 s |
| bench: 3-sparse.mdx | ADOMD.NET on .NET 8 | 21180108 | 6052 | 1 |  | 13.41 s | 10.46 s |
| bench: 3-sparse.mdx | ADOMD.NET on .NET Framework | 21180104 | 6060 | 1 |  | 13.95 s | 11.93 s |
| bench: 3-sparse.mdx | scoot 0.3.2, text | 507995284 | 2576 | 1 | 507995284 and 2576 | 14.58 s | 13.69 s |
| bench: 3-sparse.mdx | scoot, compressed text | 21171468 | 2576 | 1 | 21171468 and 2576 | 10.48 s | 10.16 s |
| bench: 3-sparse.mdx | scoot, binary | 34606488 | 2576 | 1 | 34606488 and 2576 | 8.94 s | 8.51 s |
| bench: 3-sparse.mdx | scoot, compressed binary | 7026180 | 2576 | 1 | 7026180 and 2576 | 8.39 s | 8.22 s |
| bench: 5-fact.dax | ADOMD.NET on .NET 8 | 563292588 | 5872 | 1 |  | 59.64 s | 53.54 s |
| bench: 5-fact.dax | ADOMD.NET on .NET Framework | 563292584 | 5880 | 1 |  | 107.82 s | 105.80 s |
| bench: 5-fact.dax | scoot 0.3.2, text | 3783461484 | 2388 | 1 | 3783461484 and 2388 | 50.37 s | 38.64 s |
| bench: 5-fact.dax | scoot, compressed text | 563283948 | 2388 | 1 | 563283948 and 2388 | 29.07 s | 27.21 s |
| bench: 5-fact.dax | scoot, binary | 892199204 | 2388 | 1 | 892199204 and 2388 | 13.14 s | 12.13 s |
| bench: 5-fact.dax | scoot, compressed binary | 251965556 | 2388 | 1 | 251965556 and 2388 | 10.12 s | 9.06 s |
| bench: 6-wide.dax | ADOMD.NET on .NET 8 | 1015447704 | 5872 | 1 |  | 73.87 s | 69.18 s |
| bench: 6-wide.dax | ADOMD.NET on .NET Framework | 1015447700 | 5880 | 1 |  | 130.62 s | 126.72 s |
| bench: 6-wide.dax | scoot 0.3.2, text | 4076242220 | 2388 | 1 | 4076242220 and 2388 | 61.00 s | 54.08 s |
| bench: 6-wide.dax | scoot, compressed text | 1015439064 | 2388 | 1 | 1015439064 and 2388 | 45.04 s | 39.83 s |
| bench: 6-wide.dax | scoot, binary | 1140875276 | 2388 | 1 | 1140875276 and 2388 | 21.34 s | 19.70 s |
| bench: 6-wide.dax | scoot, compressed binary | 457971820 | 2388 | 1 | 457971820 and 2388 | 18.79 s | 17.00 s |

## The driver's own settings, on .NET 8, beside the rounds

| statement | setting | reads | time, middle (least to most) | server's CPU | reader's CPU |
|---|---|---|---|---|---|
| bench: 1-grid.mdx | as it comes (the counted rounds) | 5 | 11.30 (10.94 to 12.26) s | 10.62 (10.30 to 11.53) s | 7.88 (7.80 to 8.58) s |
| bench: 1-grid.mdx | `Protocol Format=XML` | 3 | 11.01 (10.88 to 11.16) s | 10.33 (10.27 to 10.56) s | 7.62 (7.58 to 7.81) s |
| bench: 1-grid.mdx | `Transport Compression=None` | 3 | 15.46 (15.42 to 15.55) s | 14.84 (14.72 to 14.91) s | 11.19 (11.00 to 11.36) s |
| bench: 1-grid.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 15.43 (15.40 to 15.64) s | 14.95 (14.69 to 15.33) s | 11.02 (11.02 to 11.11) s |
| bench: 3-sparse.mdx | as it comes (the counted rounds) | 5 | 10.46 (10.29 to 10.67) s | 10.31 (10.16 to 10.52) s | 5.36 (5.25 to 5.38) s |
| bench: 3-sparse.mdx | `Protocol Format=XML` | 3 | 10.52 (10.43 to 10.54) s | 10.38 (10.28 to 10.38) s | 5.56 (5.38 to 5.95) s |
| bench: 3-sparse.mdx | `Transport Compression=None` | 3 | 13.90 (13.75 to 13.96) s | 13.14 (13.12 to 13.36) s | 7.59 (7.55 to 7.62) s |
| bench: 3-sparse.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 13.94 (13.86 to 13.94) s | 13.20 (13.11 to 13.33) s | 7.77 (7.73 to 7.84) s |
| bench: 5-fact.dax | as it comes (the counted rounds) | 3 | 53.54 (53.29 to 56.19) s | 28.62 (28.42 to 28.77) s | 53.59 (53.34 to 56.22) s |
| bench: 5-fact.dax | `Protocol Format=XML` | 1 | 54.03 s | 27.86 s | 54.08 s |
| bench: 5-fact.dax | `Transport Compression=None` | 1 | 68.65 s | 43.03 s | 68.67 s |
| bench: 5-fact.dax | `Protocol Format=XML;Transport Compression=None` | 1 | 69.10 s | 42.88 s | 68.69 s |
| bench: 6-wide.dax | as it comes (the counted rounds) | 3 | 69.18 (64.28 to 72.02) s | 42.22 (42.11 to 42.86) s | 69.23 (64.31 to 72.08) s |
| bench: 6-wide.dax | `Protocol Format=XML` | 1 | 64.63 s | 41.98 s | 64.67 s |
| bench: 6-wide.dax | `Transport Compression=None` | 1 | 81.69 s | 51.55 s | 81.61 s |
| bench: 6-wide.dax | `Protocol Format=XML;Transport Compression=None` | 1 | 77.54 s | 52.17 s | 77.59 s |

## What a fresh process costs the driver

| statement | arm | first read in the process | second read in the same process | around the process, less its own clock (middle of the counted) |
|---|---|---|---|---|
| bench: 1-grid.mdx | ADOMD.NET on .NET 8 | 10.98 s | 10.13 s | 0.17 s |
| bench: 1-grid.mdx | ADOMD.NET on .NET Framework | 14.59 s | 14.73 s | 0.16 s |
| bench: 1-grid.mdx | scoot 0.3.2, text | | | 0.01 s |
| bench: 1-grid.mdx | scoot, compressed text | | | 0.01 s |
| bench: 1-grid.mdx | scoot, binary | | | 0.01 s |
| bench: 1-grid.mdx | scoot, compressed binary | | | 0.01 s |
| bench: 3-sparse.mdx | ADOMD.NET on .NET 8 | 10.49 s | 9.98 s | 0.15 s |
| bench: 3-sparse.mdx | ADOMD.NET on .NET Framework | 12.24 s | 11.97 s | 0.23 s |
| bench: 3-sparse.mdx | scoot 0.3.2, text | | | 0.01 s |
| bench: 3-sparse.mdx | scoot, compressed text | | | 0.01 s |
| bench: 3-sparse.mdx | scoot, binary | | | 0.01 s |
| bench: 3-sparse.mdx | scoot, compressed binary | | | 0.01 s |
| bench: 5-fact.dax | ADOMD.NET on .NET 8 | 53.27 s | 53.37 s | 0.19 s |
| bench: 5-fact.dax | ADOMD.NET on .NET Framework | 106.33 s | 107.88 s | 0.16 s |
| bench: 5-fact.dax | scoot 0.3.2, text | | | 0.02 s |
| bench: 5-fact.dax | scoot, compressed text | | | 0.01 s |
| bench: 5-fact.dax | scoot, binary | | | 0.01 s |
| bench: 5-fact.dax | scoot, compressed binary | | | 0.02 s |
| bench: 6-wide.dax | ADOMD.NET on .NET 8 | 67.05 s | 67.29 s | 0.18 s |
| bench: 6-wide.dax | ADOMD.NET on .NET Framework | 127.57 s | 127.60 s | 0.19 s |
| bench: 6-wide.dax | scoot 0.3.2, text | | | 0.01 s |
| bench: 6-wide.dax | scoot, compressed text | | | 0.01 s |
| bench: 6-wide.dax | scoot, binary | | | 0.01 s |
| bench: 6-wide.dax | scoot, compressed binary | | | 0.01 s |

## Properties scoot does not send today: three reads after one not counted

| statement | arm | property | time, middle (least to most) | server's CPU | received by scoot's sockets | rows |
|---|---|---|---|---|---|---|
| bench: 1-grid.mdx | scoot, compressed text | none | 10.53 (10.45 to 10.61) s | 12.11 (11.67 to 12.30) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed text | Content | 10.52 (10.25 to 10.69) s | 12.06 (11.03 to 12.09) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed text | the three activity IDs | 10.53 (10.30 to 10.58) s | 11.95 (11.36 to 12.12) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed binary | none | 7.13 (7.06 to 7.13) s | 7.38 (7.36 to 7.48) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed binary | Content | 7.19 (7.12 to 7.26) s | 7.53 (7.42 to 7.61) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | scoot, compressed binary | the three activity IDs | 7.11 (6.97 to 7.13) s | 7.38 (7.20 to 7.41) s | 14675208 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed text | none | 10.11 (10.07 to 10.30) s | 11.58 (10.61 to 11.64) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed text | Content | 10.14 (10.09 to 10.37) s | 11.06 (10.75 to 11.73) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed text | the three activity IDs | 10.17 (10.16 to 10.17) s | 11.17 (11.05 to 11.23) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed binary | none | 8.35 (8.29 to 8.46) s | 8.58 (8.48 to 8.59) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed binary | Content | 8.21 (8.18 to 8.30) s | 8.36 (8.30 to 8.48) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | scoot, compressed binary | the three activity IDs | 8.25 (8.24 to 8.27) s | 8.47 (8.42 to 8.50) s | 7026180 | 1000000 |

## The types the driver handed over, by count of cells (first read)

- bench: 1-grid.mdx, ADOMD.NET on .NET 8: System.Decimal: 1000000, System.Int64: 2000000, System.String: 2000000
- bench: 1-grid.mdx, ADOMD.NET on .NET Framework: System.Decimal: 1000000, System.Int64: 2000000, System.String: 2000000
- bench: 3-sparse.mdx, ADOMD.NET on .NET 8: System.Decimal: 250000, System.Int64: 500000, System.String: 2000000, null: 2250000
- bench: 3-sparse.mdx, ADOMD.NET on .NET Framework: System.Decimal: 250000, System.Int64: 500000, System.String: 2000000, null: 2250000
- bench: 5-fact.dax, ADOMD.NET on .NET 8: System.DateTime: 5000000, System.Decimal: 5000000, System.Double: 5000000, System.Int64: 20000000, System.String: 14500000, null: 500000
- bench: 5-fact.dax, ADOMD.NET on .NET Framework: System.DateTime: 5000000, System.Decimal: 5000000, System.Double: 5000000, System.Int64: 20000000, System.String: 14500000, null: 500000
- bench: 6-wide.dax, ADOMD.NET on .NET 8: System.Boolean: 2000000, System.DateTime: 4000000, System.Decimal: 8000000, System.Double: 12000000, System.Int64: 18000000, System.String: 14396871, null: 1603129
- bench: 6-wide.dax, ADOMD.NET on .NET Framework: System.Boolean: 2000000, System.DateTime: 4000000, System.Decimal: 8000000, System.Double: 12000000, System.Int64: 18000000, System.String: 14396871, null: 1603129
