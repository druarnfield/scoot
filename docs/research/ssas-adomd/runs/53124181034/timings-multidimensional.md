Run 53124181034, multidimensional: AMD EPYC 9V45 96-Core Processor                , 4 cores, 16 GB; commit 55159f7e6e09253e118bb9525cbbfd621452f40f.

- ADOMD.NET on .NET 8: .NET 8.0.34; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
- ADOMD.NET on .NET Framework: .NET Framework 4.8.9366.0; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)

## The counted rounds: a process a read, rows dropped

| statement | rows × columns | arm | time, middle (least to most) | over the driver on .NET 8, by round | over scoot 0.3.2, by round | first row | reader's CPU | peak working set | server's CPU | received |
|---|---|---|---|---|---|---|---|---|---|---|
| 1-dense.mdx | 2000000 × 5 | ADOMD.NET on .NET 8 | 12.87 s |  | 1.05 | 1.49 s | 11.66 s | 60 MiB | 11.09 s | 119.9 MiB |
| 1-dense.mdx | 2000000 × 5 | ADOMD.NET on .NET Framework | 21.39 s | 1.66 | 1.74 | 1.49 s | 20.11 s | 37 MiB | 10.61 s | 119.9 MiB |
| 1-dense.mdx | 2000000 × 5 | scoot 0.3.2, text | 12.30 s | 0.96 |  | 1.42 s | 9.52 s | 15 MiB | 17.61 s | 1403.4 MiB |
| 1-dense.mdx | 2000000 × 5 | scoot, compressed text | 8.02 s | 0.62 | 0.65 | 1.39 s | 5.78 s | 15 MiB | 13.36 s | 119.9 MiB |
| 1-dense.mdx | 2000000 × 5 | scoot, binary | 5.36 s | 0.42 | 0.44 | 1.38 s | 1.06 s | 14 MiB | 6.89 s | 102.9 MiB |
| 1-dense.mdx | 2000000 × 5 | scoot, compressed binary | 5.34 s | 0.41 | 0.43 | 1.41 s | 1.19 s | 15 MiB | 6.55 s | 27.1 MiB |
| 2-sparse.mdx | 2000000 × 6 | ADOMD.NET on .NET 8 | 9.63 (7.33 to 9.63) s |  | 1.24 (0.94 to 1.24) | 0.73 s | 9.73 (3.66 to 9.73) s | 60 MiB | 10.09 (8.36 to 10.09) s | 51.9 MiB |
| 2-sparse.mdx | 2000000 × 6 | ADOMD.NET on .NET Framework | 15.98 (7.65 to 15.98) s | 2.18 (1.04 to 2.18) | 2.05 (0.98 to 2.05) | 0.81 s | 15.89 (4.39 to 15.89) s | 37 MiB | 10.09 (8.58 to 10.09) s | 51.9 MiB |
| 2-sparse.mdx | 2000000 × 6 | scoot 0.3.2, text | 10.16 (7.78 to 10.16) s | 1.39 (1.06 to 1.39) |  | 0.64 s | 8.70 (2.12 to 8.70) s | 15 MiB | 17.02 (10.77 to 17.02) s | 1264.2 MiB |
| 2-sparse.mdx | 2000000 × 6 | scoot, compressed text | 7.05 (5.64 to 7.05) s | 0.96 (0.77 to 0.96) | 0.91 (0.72 to 0.91) | 0.65 s | 5.33 (1.30 to 5.33) s | 15 MiB | 10.77 (8.47 to 10.77) s | 51.9 MiB |
| 2-sparse.mdx | 2000000 × 6 | scoot, binary | 6.75 (4.63 to 6.75) s | 0.92 (0.63 to 0.92) | 0.87 (0.59 to 0.87) | 0.65 s | 1.11 (0.45 to 1.11) s | 14 MiB | 7.27 (6.05 to 7.27) s | 73.5 MiB |
| 2-sparse.mdx | 2000000 × 6 | scoot, compressed binary | 6.72 (4.49 to 6.72) s | 0.92 (0.61 to 0.92) | 0.86 (0.58 to 0.86) | 0.64 s | 1.28 (0.41 to 1.28) s | 14 MiB | 7.09 (5.53 to 7.09) s | 14.7 MiB |
| 1-sales.mdx | 60391 × 7 | ADOMD.NET on .NET 8 | 2.71 s |  | 1.65 | 1.16 s | 1.88 s | 60 MiB | 1.30 s | 4.8 MiB |
| 1-sales.mdx | 60391 × 7 | ADOMD.NET on .NET Framework | 2.08 s | 0.77 | 1.26 | 1.24 s | 1.06 s | 37 MiB | 1.33 s | 4.8 MiB |
| 1-sales.mdx | 60391 × 7 | scoot 0.3.2, text | 1.65 s | 0.61 |  | 1.12 s | 0.50 s | 14 MiB | 1.70 s | 76.0 MiB |
| 1-sales.mdx | 60391 × 7 | scoot, compressed text | 1.34 s | 0.49 | 0.81 | 1.08 s | 0.30 s | 14 MiB | 1.34 s | 4.8 MiB |
| 1-sales.mdx | 60391 × 7 | scoot, binary | 1.14 s | 0.42 | 0.69 | 1.08 s | 0.11 s | 13 MiB | 1.12 s | 9.2 MiB |
| 1-sales.mdx | 60391 × 7 | scoot, compressed binary | 1.14 s | 0.42 | 0.69 | 1.09 s | 0.11 s | 13 MiB | 1.16 s | 1.7 MiB |
| 5-customers.dax | 18484 × 40 | ADOMD.NET on .NET 8 | 1.71 s |  | 2.21 | 0.12 s | 1.92 s | 60 MiB | 0.50 s | 9.7 MiB |
| 5-customers.dax | 18484 × 40 | ADOMD.NET on .NET Framework | 1.47 s | 0.86 | 1.89 | 0.17 s | 1.48 s | 38 MiB | 0.52 s | 9.7 MiB |
| 5-customers.dax | 18484 × 40 | scoot 0.3.2, text | 0.77 s | 0.45 |  | 0.02 s | 0.50 s | 14 MiB | 0.80 s | 71.5 MiB |
| 5-customers.dax | 18484 × 40 | scoot, compressed text | 0.42 s | 0.25 | 0.55 | 0.02 s | 0.34 s | 14 MiB | 0.42 s | 9.7 MiB |
| 5-customers.dax | 18484 × 40 | scoot, binary | 0.24 s | 0.14 | 0.32 | 0.02 s | 0.17 s | 13 MiB | 0.25 s | 13.6 MiB |
| 5-customers.dax | 18484 × 40 | scoot, compressed binary | 0.21 s | 0.12 | 0.27 | 0.02 s | 0.11 s | 13 MiB | 0.22 s | 3.3 MiB |

## Through the relay, which counts: one read an arm

| statement | arm | to the client | to the server | connections | scoot's own count, received and sent | time through the relay | time direct, middle |
|---|---|---|---|---|---|---|---|
| 1-dense.mdx | ADOMD.NET on .NET 8 | 125681200 | 6052 | 1 |  | 15.68 s | 12.87 s |
| 1-dense.mdx | ADOMD.NET on .NET Framework | 125681204 | 6060 | 1 |  | 23.49 s | 21.39 s |
| 1-dense.mdx | scoot 0.3.2, text | 1471622644 | 2568 | 1 | 1471622644 and 2568 | 15.05 s | 12.30 s |
| 1-dense.mdx | scoot, compressed text | 125672668 | 2568 | 1 | 125672668 and 2568 | 8.03 s | 8.02 s |
| 1-dense.mdx | scoot, binary | 107855536 | 2568 | 1 | 107855536 and 2568 | 5.58 s | 5.36 s |
| 1-dense.mdx | scoot, compressed binary | 28389864 | 2568 | 1 | 28389864 and 2568 | 5.39 s | 5.34 s |
| 2-sparse.mdx | ADOMD.NET on .NET 8 | 54462356 | 6080 | 1 |  | 12.30 s | 9.63 s |
| 2-sparse.mdx | ADOMD.NET on .NET 8 | 13630656 | 6104 | 1 |  | 9.65 s | 9.63 s |
| 2-sparse.mdx | ADOMD.NET on .NET Framework | 54462356 | 6088 | 1 |  | 18.75 s | 15.98 s |
| 2-sparse.mdx | ADOMD.NET on .NET Framework | 13630656 | 6104 | 1 |  | 9.70 s | 15.98 s |
| 2-sparse.mdx | scoot 0.3.2, text | 1325571124 | 2592 | 1 | 1325571124 and 2592 | 12.21 s | 10.16 s |
| 2-sparse.mdx | scoot 0.3.2, text | 326746216 | 2628 | 1 | 326746216 and 2628 | 7.79 s | 10.16 s |
| 2-sparse.mdx | scoot, compressed text | 54453820 | 2592 | 1 | 54453820 and 2592 | 5.85 s | 7.05 s |
| 2-sparse.mdx | scoot, compressed text | 13622124 | 2628 | 1 | 13622124 and 2628 | 7.16 s | 7.05 s |
| 2-sparse.mdx | scoot, binary | 77054668 | 2592 | 1 | 77054668 and 2592 | 4.70 s | 6.75 s |
| 2-sparse.mdx | scoot, binary | 42136920 | 2628 | 1 | 42136920 and 2628 | 6.78 s | 6.75 s |
| 2-sparse.mdx | scoot, compressed binary | 15417860 | 2592 | 1 | 15417860 and 2592 | 4.50 s | 6.72 s |
| 2-sparse.mdx | scoot, compressed binary | 6648176 | 2628 | 1 | 6648176 and 2628 | 6.66 s | 6.72 s |
| 1-sales.mdx | ADOMD.NET on .NET 8 | 5040856 | 6172 | 1 |  | 4.62 s | 2.71 s |
| 1-sales.mdx | ADOMD.NET on .NET Framework | 5040852 | 6176 | 1 |  | 4.11 s | 2.08 s |
| 1-sales.mdx | scoot 0.3.2, text | 79640696 | 2696 | 1 | 79640696 and 2696 | 1.82 s | 1.65 s |
| 1-sales.mdx | scoot, compressed text | 5032320 | 2696 | 1 | 5032320 and 2696 | 1.36 s | 1.34 s |
| 1-sales.mdx | scoot, binary | 9643044 | 2696 | 1 | 9643044 and 2696 | 1.21 s | 1.14 s |
| 1-sales.mdx | scoot, compressed binary | 1741852 | 2696 | 1 | 1741852 and 2696 | 1.14 s | 1.14 s |
| 5-customers.dax | ADOMD.NET on .NET 8 | 10164912 | 5872 | 1 |  | 3.84 s | 1.71 s |
| 5-customers.dax | ADOMD.NET on .NET Framework | 10164912 | 5872 | 1 |  | 3.52 s | 1.47 s |
| 5-customers.dax | scoot 0.3.2, text | 74994252 | 2396 | 1 | 74994252 and 2396 | 0.83 s | 0.77 s |
| 5-customers.dax | scoot, compressed text | 10156380 | 2396 | 1 | 10156380 and 2396 | 0.48 s | 0.42 s |
| 5-customers.dax | scoot, binary | 14228312 | 2396 | 1 | 14228312 and 2396 | 0.27 s | 0.24 s |
| 5-customers.dax | scoot, compressed binary | 3486628 | 2396 | 1 | 3486628 and 2396 | 0.23 s | 0.21 s |

## The driver's own settings, on .NET 8, beside the rounds

| statement | setting | reads | time, middle (least to most) | server's CPU | reader's CPU |
|---|---|---|---|---|---|
| 1-dense.mdx | as it comes (the counted rounds) | 1 | 12.87 s | 11.09 s | 11.66 s |
| 1-dense.mdx | `Protocol Format=XML` | 3 | 13.62 (13.12 to 13.90) s | 11.36 (10.97 to 11.50) s | 12.42 (11.97 to 12.59) s |
| 1-dense.mdx | `Transport Compression=None` | 3 | 19.08 (18.74 to 19.20) s | 17.33 (17.17 to 17.62) s | 17.84 (17.52 to 17.98) s |
| 1-dense.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 19.02 (18.87 to 19.21) s | 17.56 (17.20 to 17.67) s | 17.84 (17.64 to 18.02) s |
| 2-sparse.mdx | as it comes (the counted rounds) | 2 | 9.63 (7.33 to 9.63) s | 10.09 (8.36 to 10.09) s | 9.73 (3.66 to 9.73) s |
| 2-sparse.mdx | `Protocol Format=XML` | 6 | 9.47 (7.37 to 9.85) s | 9.94 (8.52 to 10.27) s | 9.55 (3.53 to 9.92) s |
| 2-sparse.mdx | `Transport Compression=None` | 6 | 14.87 (8.05 to 15.12) s | 15.58 (10.23 to 16.09) s | 14.91 (4.94 to 15.14) s |
| 2-sparse.mdx | `Protocol Format=XML;Transport Compression=None` | 6 | 14.66 (8.04 to 15.02) s | 15.80 (10.28 to 15.98) s | 14.72 (4.86 to 15.11) s |
| 1-sales.mdx | as it comes (the counted rounds) | 1 | 2.71 s | 1.30 s | 1.88 s |
| 1-sales.mdx | `Protocol Format=XML` | 3 | 2.77 (2.74 to 2.79) s | 1.33 (1.33 to 1.41) s | 1.88 (1.88 to 1.92) s |
| 1-sales.mdx | `Transport Compression=None` | 3 | 2.98 (2.94 to 3.00) s | 1.73 (1.67 to 1.77) s | 2.16 (2.12 to 2.17) s |
| 1-sales.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 2.98 (2.97 to 2.98) s | 1.77 (1.67 to 1.78) s | 2.16 (2.16 to 2.17) s |
| 5-customers.dax | as it comes (the counted rounds) | 1 | 1.71 s | 0.50 s | 1.92 s |
| 5-customers.dax | `Protocol Format=XML` | 1 | 1.71 s | 0.45 s | 1.88 s |
| 5-customers.dax | `Transport Compression=None` | 1 | 2.01 s | 0.77 s | 2.23 s |
| 5-customers.dax | `Protocol Format=XML;Transport Compression=None` | 1 | 1.96 s | 0.73 s | 2.19 s |

## What a fresh process costs the driver

| statement | arm | first read in the process | second read in the same process | around the process, less its own clock (middle of the counted) |
|---|---|---|---|---|
| 1-dense.mdx | ADOMD.NET on .NET 8 | 13.33 s | 11.89 s | 0.15 s |
| 1-dense.mdx | ADOMD.NET on .NET Framework | 21.31 s | 20.95 s | 0.14 s |
| 1-dense.mdx | scoot 0.3.2, text | | | 0.01 s |
| 1-dense.mdx | scoot, compressed text | | | 0.01 s |
| 1-dense.mdx | scoot, binary | | | 0.01 s |
| 1-dense.mdx | scoot, compressed binary | | | 0.01 s |
| 2-sparse.mdx | ADOMD.NET on .NET 8 | 9.78 s | 8.94 s | 0.16 s |
| 2-sparse.mdx | ADOMD.NET on .NET Framework | 16.08 s | 15.75 s | 0.16 s |
| 2-sparse.mdx | scoot 0.3.2, text | | | 0.01 s |
| 2-sparse.mdx | scoot, compressed text | | | 0.01 s |
| 2-sparse.mdx | scoot, binary | | | 0.01 s |
| 2-sparse.mdx | scoot, compressed binary | | | 0.01 s |
| 1-sales.mdx | ADOMD.NET on .NET 8 | 2.73 s | 1.53 s | 0.16 s |
| 1-sales.mdx | ADOMD.NET on .NET Framework | 2.08 s | 1.95 s | 0.16 s |
| 1-sales.mdx | scoot 0.3.2, text | | | 0.01 s |
| 1-sales.mdx | scoot, compressed text | | | 0.01 s |
| 1-sales.mdx | scoot, binary | | | 0.01 s |
| 1-sales.mdx | scoot, compressed binary | | | 0.01 s |
| 5-customers.dax | ADOMD.NET on .NET 8 | 1.83 s | 0.64 s | 0.16 s |
| 5-customers.dax | ADOMD.NET on .NET Framework | 1.42 s | 1.35 s | 0.15 s |
| 5-customers.dax | scoot 0.3.2, text | | | 0.01 s |
| 5-customers.dax | scoot, compressed text | | | 0.01 s |
| 5-customers.dax | scoot, binary | | | 0.01 s |
| 5-customers.dax | scoot, compressed binary | | | 0.01 s |

## What printing an undeclared cell costs the binary reader: compressed binary, three reads each after one not counted, turn about

| statement | not printed | printed | printed over not, by round | reader's CPU, not printed and printed |
|---|---|---|---|---|

## The types the driver handed over, by count of cells (first read)

- 1-dense.mdx, ADOMD.NET on .NET 8: System.Decimal: 2000000, System.Int32: 4000000, System.String: 4000000
- 1-dense.mdx, ADOMD.NET on .NET Framework: System.Decimal: 2000000, System.Int32: 4000000, System.String: 4000000
- 2-sparse.mdx, ADOMD.NET on .NET 8: System.Decimal: 500000, System.Int32: 1000000, System.String: 6000000, null: 4500000
- 2-sparse.mdx, ADOMD.NET on .NET Framework: System.Decimal: 500000, System.Int32: 1000000, System.String: 6000000, null: 4500000
- 1-sales.mdx, ADOMD.NET on .NET 8: System.Decimal: 181173, System.Int32: 60391, System.String: 181173
- 1-sales.mdx, ADOMD.NET on .NET Framework: System.Decimal: 181173, System.Int32: 60391, System.String: 181173
- 5-customers.dax, ADOMD.NET on .NET 8: System.DateTime: 36968, System.Decimal: 18484, System.Int64: 73936, System.String: 609972
- 5-customers.dax, ADOMD.NET on .NET Framework: System.DateTime: 36968, System.Decimal: 18484, System.Int64: 73936, System.String: 609972
