Run 53130145090, multidimensional: AMD EPYC 7763 64-Core Processor                , 4 cores, 16 GB; commit 8b197cb50ad38f1f4c03f8179ef223847c58e01c.

- ADOMD.NET on .NET 8: .NET 8.0.34; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
- ADOMD.NET on .NET Framework: .NET Framework 4.8.9366.0; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)

## The counted rounds: a process a read, rows dropped

| statement | rows × columns | arm | time, middle (least to most) | over the driver on .NET 8, by round | over scoot 0.3.2, by round | first row | reader's CPU | peak working set | server's CPU | received |
|---|---|---|---|---|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | 2000000 × 5 | ADOMD.NET on .NET 8 | 21.18 (20.96 to 21.83) s |  | 0.94 (0.93 to 0.97) | 2.14 s | 19.53 (19.30 to 20.14) s | 60 MiB | 20.39 (20.33 to 20.44) s | 119.9 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | ADOMD.NET on .NET Framework | 38.29 (37.88 to 38.89) s | 1.79 (1.74 to 1.84) | 1.70 (1.65 to 1.73) | 2.18 s | 36.33 (35.97 to 36.52) s | 37 MiB | 19.83 (19.77 to 20.19) s | 119.9 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | scoot 0.3.2, text | 22.45 (22.40 to 23.13) s | 1.06 (1.03 to 1.08) |  | 2.01 s | 19.11 (18.59 to 19.34) s | 15 MiB | 32.59 (32.41 to 33.28) s | 1403.4 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | scoot, compressed text | 14.53 (14.29 to 14.79) s | 0.68 (0.67 to 0.69) | 0.64 (0.64 to 0.65) | 1.99 s | 11.84 (11.69 to 12.33) s | 15 MiB | 23.17 (22.45 to 23.41) s | 119.9 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | scoot, binary | 8.75 (8.57 to 8.91) s | 0.41 (0.40 to 0.42) | 0.39 (0.38 to 0.39) | 2.01 s | 2.53 (2.47 to 2.77) s | 14 MiB | 11.55 (11.08 to 11.62) s | 102.9 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | scoot, compressed binary | 8.40 (8.21 to 8.47) s | 0.39 (0.39 to 0.40) | 0.37 (0.36 to 0.38) | 2.03 s | 2.11 (1.89 to 2.41) s | 14 MiB | 10.33 (10.05 to 10.64) s | 27.1 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | ADOMD.NET on .NET 8 | 15.71 (15.43 to 16.10) s |  | 0.80 (0.79 to 0.85) | 0.36 s | 15.88 (15.56 to 16.20) s | 60 MiB | 17.30 (16.95 to 18.08) s | 51.9 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | ADOMD.NET on .NET Framework | 28.52 (27.71 to 28.75) s | 1.78 (1.74 to 1.86) | 1.46 (1.40 to 1.51) | 0.43 s | 28.31 (27.55 to 28.58) s | 37 MiB | 17.84 (16.69 to 18.16) s | 51.9 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | scoot 0.3.2, text | 19.54 (18.92 to 19.85) s | 1.24 (1.18 to 1.27) |  | 0.23 s | 14.47 (14.06 to 14.64) s | 15 MiB | 31.20 (29.84 to 31.78) s | 1264.2 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | scoot, compressed text | 10.60 (10.30 to 10.78) s | 0.67 (0.66 to 0.70) | 0.55 (0.53 to 0.56) | 0.23 s | 9.50 (9.27 to 9.69) s | 15 MiB | 19.22 (18.53 to 19.81) s | 51.9 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | scoot, binary | 7.31 (7.17 to 7.40) s | 0.46 (0.45 to 0.48) | 0.38 (0.37 to 0.39) | 0.23 s | 1.73 (1.52 to 1.84) s | 14 MiB | 9.58 (9.30 to 9.92) s | 73.5 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | scoot, compressed binary | 7.00 (6.86 to 7.11) s | 0.44 (0.43 to 0.46) | 0.36 (0.35 to 0.37) | 0.23 s | 1.70 (1.59 to 1.83) s | 14 MiB | 8.47 (8.31 to 8.92) s | 14.7 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | ADOMD.NET on .NET 8 | 3.78 (3.75 to 3.83) s |  | 1.40 (1.37 to 1.43) | 1.85 s | 2.44 (2.39 to 2.45) s | 60 MiB | 2.23 (2.14 to 2.25) s | 4.8 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | ADOMD.NET on .NET Framework | 3.43 (3.39 to 3.48) s | 0.90 (0.89 to 0.93) | 1.27 (1.26 to 1.28) | 1.91 s | 1.78 (1.77 to 1.84) s | 37 MiB | 2.17 (2.16 to 2.22) s | 4.8 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | scoot 0.3.2, text | 2.69 (2.68 to 2.74) s | 0.71 (0.70 to 0.73) |  | 1.72 s | 0.89 (0.86 to 0.91) s | 14 MiB | 2.72 (2.69 to 2.73) s | 76.0 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | scoot, compressed text | 2.22 (2.20 to 2.25) s | 0.59 (0.57 to 0.60) | 0.82 (0.82 to 0.83) | 1.72 s | 0.48 (0.45 to 0.52) s | 14 MiB | 2.22 (2.20 to 2.23) s | 4.8 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | scoot, binary | 1.83 (1.83 to 1.85) s | 0.48 (0.48 to 0.49) | 0.68 (0.67 to 0.69) | 1.71 s | 0.17 (0.12 to 0.19) s | 13 MiB | 1.83 (1.81 to 1.86) s | 9.2 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | scoot, compressed binary | 1.78 (1.77 to 1.82) s | 0.47 (0.46 to 0.48) | 0.66 (0.66 to 0.67) | 1.72 s | 0.11 (0.08 to 0.12) s | 12 MiB | 1.78 (1.77 to 1.83) s | 1.7 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | ADOMD.NET on .NET 8 | 11.88 (11.83 to 12.09) s |  | 0.91 (0.91 to 0.92) | 1.19 s | 5.59 (5.41 to 5.80) s | 60 MiB | 14.03 (13.86 to 14.12) s | 13.0 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | ADOMD.NET on .NET Framework | 12.44 (12.39 to 13.53) s | 1.05 (1.03 to 1.12) | 0.95 (0.95 to 1.02) | 1.24 s | 7.59 (7.34 to 8.09) s | 37 MiB | 14.22 (14.16 to 15.11) s | 13.0 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | scoot 0.3.2, text | 13.04 (13.01 to 13.31) s | 1.10 (1.09 to 1.10) |  | 1.03 s | 4.78 (4.11 to 5.00) s | 15 MiB | 18.91 (18.59 to 19.03) s | 311.6 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | scoot, compressed text | 11.50 (11.34 to 11.63) s | 0.97 (0.94 to 0.98) | 0.88 (0.85 to 0.89) | 1.04 s | 2.56 (2.30 to 2.70) s | 15 MiB | 14.08 (13.81 to 14.12) s | 13.0 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | scoot, binary | 10.99 (10.86 to 11.07) s | 0.92 (0.92 to 0.93) | 0.83 (0.83 to 0.85) | 1.03 s | 0.59 (0.55 to 0.83) s | 14 MiB | 11.88 (11.66 to 11.98) s | 40.2 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | scoot, compressed binary | 10.81 (10.75 to 10.88) s | 0.91 (0.89 to 0.92) | 0.82 (0.81 to 0.84) | 1.04 s | 0.64 (0.52 to 0.78) s | 14 MiB | 11.36 (11.28 to 11.45) s | 6.3 MiB |
| awmd: 5-customers.dax | 18484 × 40 | ADOMD.NET on .NET 8 | 2.13 (2.09 to 2.20) s |  | 1.50 (1.46 to 1.52) | 0.15 s | 2.45 (2.41 to 2.52) s | 60 MiB | 0.80 (0.77 to 0.89) s | 9.7 MiB |
| awmd: 5-customers.dax | 18484 × 40 | ADOMD.NET on .NET Framework | 2.39 (2.37 to 2.43) s | 1.12 (1.07 to 1.16) | 1.68 (1.64 to 1.70) | 0.22 s | 2.44 (2.42 to 2.44) s | 37 MiB | 0.78 (0.73 to 0.83) s | 9.7 MiB |
| awmd: 5-customers.dax | 18484 × 40 | scoot 0.3.2, text | 1.43 (1.42 to 1.45) s | 0.67 (0.66 to 0.68) |  | 0.02 s | 1.19 (1.09 to 1.23) s | 14 MiB | 1.52 (1.47 to 1.56) s | 71.5 MiB |
| awmd: 5-customers.dax | 18484 × 40 | scoot, compressed text | 0.81 (0.79 to 0.87) s | 0.38 (0.38 to 0.39) | 0.57 (0.55 to 0.60) | 0.02 s | 0.41 (0.39 to 0.67) s | 14 MiB | 0.88 (0.78 to 0.92) s | 9.7 MiB |
| awmd: 5-customers.dax | 18484 × 40 | scoot, binary | 0.40 (0.39 to 0.41) s | 0.19 (0.18 to 0.20) | 0.28 (0.27 to 0.29) | 0.02 s | 0.28 (0.16 to 0.34) s | 13 MiB | 0.41 (0.39 to 0.41) s | 13.6 MiB |
| awmd: 5-customers.dax | 18484 × 40 | scoot, compressed binary | 0.30 (0.30 to 0.31) s | 0.14 (0.14 to 0.14) | 0.21 (0.21 to 0.21) | 0.02 s | 0.23 (0.20 to 0.27) s | 13 MiB | 0.30 (0.30 to 0.33) s | 3.3 MiB |

## Through the relay, which counts: one read an arm

| statement | arm | to the client | to the server | connections | scoot's own count, received and sent | time through the relay | time direct, middle |
|---|---|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | ADOMD.NET on .NET 8 | 125681200 | 6052 | 1 |  | 23.88 s | 21.18 s |
| benchmd: 1-dense.mdx | ADOMD.NET on .NET Framework | 125681204 | 6060 | 1 |  | 40.18 s | 38.29 s |
| benchmd: 1-dense.mdx | scoot 0.3.2, text | 1471622644 | 2568 | 1 | 1471622644 and 2568 | 28.80 s | 22.45 s |
| benchmd: 1-dense.mdx | scoot, compressed text | 125672664 | 2568 | 1 | 125672664 and 2568 | 14.94 s | 14.53 s |
| benchmd: 1-dense.mdx | scoot, binary | 107855536 | 2568 | 1 | 107855536 and 2568 | 8.58 s | 8.75 s |
| benchmd: 1-dense.mdx | scoot, compressed binary | 28389864 | 2568 | 1 | 28389864 and 2568 | 8.26 s | 8.40 s |
| benchmd: 2-sparse.mdx | ADOMD.NET on .NET 8 | 54462356 | 6080 | 1 |  | 17.89 s | 15.71 s |
| benchmd: 2-sparse.mdx | ADOMD.NET on .NET Framework | 54462356 | 6088 | 1 |  | 30.26 s | 28.52 s |
| benchmd: 2-sparse.mdx | scoot 0.3.2, text | 1325571124 | 2592 | 1 | 1325571124 and 2592 | 23.83 s | 19.54 s |
| benchmd: 2-sparse.mdx | scoot, compressed text | 54453820 | 2592 | 1 | 54453820 and 2592 | 10.27 s | 10.60 s |
| benchmd: 2-sparse.mdx | scoot, binary | 77054668 | 2592 | 1 | 77054668 and 2592 | 7.24 s | 7.31 s |
| benchmd: 2-sparse.mdx | scoot, compressed binary | 15417860 | 2592 | 1 | 15417860 and 2592 | 7.19 s | 7.00 s |
| awmd: 1-sales.mdx | ADOMD.NET on .NET 8 | 5040852 | 6172 | 1 |  | 5.77 s | 3.78 s |
| awmd: 1-sales.mdx | ADOMD.NET on .NET Framework | 5040852 | 6176 | 1 |  | 5.55 s | 3.43 s |
| awmd: 1-sales.mdx | scoot 0.3.2, text | 79640696 | 2696 | 1 | 79640696 and 2696 | 3.25 s | 2.69 s |
| awmd: 1-sales.mdx | scoot, compressed text | 5032320 | 2696 | 1 | 5032320 and 2696 | 2.39 s | 2.22 s |
| awmd: 1-sales.mdx | scoot, binary | 9643044 | 2696 | 1 | 9643044 and 2696 | 1.90 s | 1.83 s |
| awmd: 1-sales.mdx | scoot, compressed binary | 1741852 | 2696 | 1 | 1741852 and 2696 | 1.82 s | 1.78 s |
| awmd: 2-sparse.mdx | ADOMD.NET on .NET 8 | 13630660 | 6104 | 1 |  | 13.73 s | 11.88 s |
| awmd: 2-sparse.mdx | ADOMD.NET on .NET Framework | 13630660 | 6104 | 1 |  | 14.76 s | 12.44 s |
| awmd: 2-sparse.mdx | scoot 0.3.2, text | 326746216 | 2628 | 1 | 326746216 and 2628 | 13.30 s | 13.04 s |
| awmd: 2-sparse.mdx | scoot, compressed text | 13622128 | 2628 | 1 | 13622128 and 2628 | 11.45 s | 11.50 s |
| awmd: 2-sparse.mdx | scoot, binary | 42136920 | 2628 | 1 | 42136920 and 2628 | 10.93 s | 10.99 s |
| awmd: 2-sparse.mdx | scoot, compressed binary | 6648176 | 2628 | 1 | 6648176 and 2628 | 10.73 s | 10.81 s |
| awmd: 5-customers.dax | ADOMD.NET on .NET 8 | 10164912 | 5872 | 1 |  | 4.44 s | 2.13 s |
| awmd: 5-customers.dax | ADOMD.NET on .NET Framework | 10164912 | 5872 | 1 |  | 4.61 s | 2.39 s |
| awmd: 5-customers.dax | scoot 0.3.2, text | 74994252 | 2396 | 1 | 74994252 and 2396 | 1.64 s | 1.43 s |
| awmd: 5-customers.dax | scoot, compressed text | 10156380 | 2396 | 1 | 10156380 and 2396 | 0.91 s | 0.81 s |
| awmd: 5-customers.dax | scoot, binary | 14228312 | 2396 | 1 | 14228312 and 2396 | 0.45 s | 0.40 s |
| awmd: 5-customers.dax | scoot, compressed binary | 3486628 | 2396 | 1 | 3486628 and 2396 | 0.37 s | 0.30 s |

## The driver's own settings, on .NET 8, beside the rounds

| statement | setting | reads | time, middle (least to most) | server's CPU | reader's CPU |
|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | as it comes (the counted rounds) | 5 | 21.18 (20.96 to 21.83) s | 20.39 (20.33 to 20.44) s | 19.53 (19.30 to 20.14) s |
| benchmd: 1-dense.mdx | `Protocol Format=XML` | 3 | 20.64 (20.38 to 21.03) s | 20.50 (20.23 to 21.06) s | 18.95 (18.72 to 19.42) s |
| benchmd: 1-dense.mdx | `Transport Compression=None` | 3 | 30.83 (30.58 to 30.99) s | 31.62 (31.59 to 31.81) s | 29.22 (28.95 to 29.38) s |
| benchmd: 1-dense.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 30.56 (30.41 to 30.87) s | 31.67 (31.36 to 31.80) s | 28.80 (28.75 to 29.19) s |
| benchmd: 2-sparse.mdx | as it comes (the counted rounds) | 5 | 15.71 (15.43 to 16.10) s | 17.30 (16.95 to 18.08) s | 15.88 (15.56 to 16.20) s |
| benchmd: 2-sparse.mdx | `Protocol Format=XML` | 3 | 15.68 (15.49 to 15.92) s | 17.70 (17.33 to 17.92) s | 15.81 (15.64 to 16.05) s |
| benchmd: 2-sparse.mdx | `Transport Compression=None` | 3 | 25.24 (24.99 to 25.48) s | 29.09 (27.94 to 29.14) s | 25.33 (25.09 to 25.56) s |
| benchmd: 2-sparse.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 24.85 (24.55 to 25.57) s | 28.31 (28.00 to 28.69) s | 24.92 (24.70 to 25.66) s |
| awmd: 1-sales.mdx | as it comes (the counted rounds) | 5 | 3.78 (3.75 to 3.83) s | 2.23 (2.14 to 2.25) s | 2.44 (2.39 to 2.45) s |
| awmd: 1-sales.mdx | `Protocol Format=XML` | 3 | 3.90 (3.84 to 3.91) s | 2.20 (2.19 to 2.27) s | 2.53 (2.50 to 2.55) s |
| awmd: 1-sales.mdx | `Transport Compression=None` | 3 | 4.38 (4.30 to 4.40) s | 2.89 (2.86 to 2.91) s | 3.08 (2.98 to 3.09) s |
| awmd: 1-sales.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 4.32 (4.31 to 4.36) s | 2.91 (2.81 to 2.94) s | 3.02 (2.97 to 3.08) s |
| awmd: 2-sparse.mdx | as it comes (the counted rounds) | 5 | 11.88 (11.83 to 12.09) s | 14.03 (13.86 to 14.12) s | 5.59 (5.41 to 5.80) s |
| awmd: 2-sparse.mdx | `Protocol Format=XML` | 3 | 11.87 (11.72 to 11.98) s | 14.09 (13.88 to 14.22) s | 5.41 (5.34 to 5.47) s |
| awmd: 2-sparse.mdx | `Transport Compression=None` | 3 | 13.38 (13.24 to 13.55) s | 17.78 (17.77 to 17.78) s | 8.22 (8.11 to 8.38) s |
| awmd: 2-sparse.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 13.43 (13.34 to 13.50) s | 17.67 (17.47 to 17.81) s | 8.38 (8.03 to 8.41) s |
| awmd: 5-customers.dax | as it comes (the counted rounds) | 3 | 2.13 (2.09 to 2.20) s | 0.80 (0.77 to 0.89) s | 2.45 (2.41 to 2.52) s |
| awmd: 5-customers.dax | `Protocol Format=XML` | 1 | 2.14 s | 0.83 s | 2.50 s |
| awmd: 5-customers.dax | `Transport Compression=None` | 1 | 2.54 s | 1.34 s | 2.81 s |
| awmd: 5-customers.dax | `Protocol Format=XML;Transport Compression=None` | 1 | 2.54 s | 1.27 s | 2.86 s |

## What a fresh process costs the driver

| statement | arm | first read in the process | second read in the same process | around the process, less its own clock (middle of the counted) |
|---|---|---|---|---|
| benchmd: 1-dense.mdx | ADOMD.NET on .NET 8 | 21.13 s | 19.64 s | 0.19 s |
| benchmd: 1-dense.mdx | ADOMD.NET on .NET Framework | 37.54 s | 36.65 s | 0.16 s |
| benchmd: 1-dense.mdx | scoot 0.3.2, text | | | 0.02 s |
| benchmd: 1-dense.mdx | scoot, compressed text | | | 0.02 s |
| benchmd: 1-dense.mdx | scoot, binary | | | 0.01 s |
| benchmd: 1-dense.mdx | scoot, compressed binary | | | 0.01 s |
| benchmd: 2-sparse.mdx | ADOMD.NET on .NET 8 | 15.30 s | 14.16 s | 0.18 s |
| benchmd: 2-sparse.mdx | ADOMD.NET on .NET Framework | 27.54 s | 27.30 s | 0.17 s |
| benchmd: 2-sparse.mdx | scoot 0.3.2, text | | | 0.01 s |
| benchmd: 2-sparse.mdx | scoot, compressed text | | | 0.01 s |
| benchmd: 2-sparse.mdx | scoot, binary | | | 0.01 s |
| benchmd: 2-sparse.mdx | scoot, compressed binary | | | 0.01 s |
| awmd: 1-sales.mdx | ADOMD.NET on .NET 8 | 3.78 s | 2.47 s | 0.19 s |
| awmd: 1-sales.mdx | ADOMD.NET on .NET Framework | 3.47 s | 3.31 s | 0.17 s |
| awmd: 1-sales.mdx | scoot 0.3.2, text | | | 0.01 s |
| awmd: 1-sales.mdx | scoot, compressed text | | | 0.01 s |
| awmd: 1-sales.mdx | scoot, binary | | | 0.01 s |
| awmd: 1-sales.mdx | scoot, compressed binary | | | 0.02 s |
| awmd: 2-sparse.mdx | ADOMD.NET on .NET 8 | 11.79 s | 11.49 s | 0.19 s |
| awmd: 2-sparse.mdx | ADOMD.NET on .NET Framework | 12.40 s | 12.25 s | 0.17 s |
| awmd: 2-sparse.mdx | scoot 0.3.2, text | | | 0.01 s |
| awmd: 2-sparse.mdx | scoot, compressed text | | | 0.01 s |
| awmd: 2-sparse.mdx | scoot, binary | | | 0.01 s |
| awmd: 2-sparse.mdx | scoot, compressed binary | | | 0.01 s |
| awmd: 5-customers.dax | ADOMD.NET on .NET 8 | 2.24 s | 1.07 s | 0.18 s |
| awmd: 5-customers.dax | ADOMD.NET on .NET Framework | 2.42 s | 2.23 s | 0.16 s |
| awmd: 5-customers.dax | scoot 0.3.2, text | | | 0.01 s |
| awmd: 5-customers.dax | scoot, compressed text | | | 0.01 s |
| awmd: 5-customers.dax | scoot, binary | | | 0.01 s |
| awmd: 5-customers.dax | scoot, compressed binary | | | 0.01 s |

## Properties scoot does not send today: three reads after one not counted

| statement | arm | property | time, middle (least to most) | server's CPU | received by scoot's sockets | rows |
|---|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | scoot, compressed text | none | 14.41 (14.36 to 14.62) s | 22.61 (22.11 to 23.53) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed text | Content | 14.44 (14.43 to 14.51) s | 23.02 (22.44 to 23.14) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed text | the three activity IDs | 14.57 (14.50 to 14.66) s | 23.14 (22.94 to 23.14) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed binary | none | 8.36 (8.27 to 8.39) s | 10.17 (9.98 to 10.22) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed binary | Content | 8.30 (8.24 to 8.41) s | 10.28 (10.23 to 10.34) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed binary | the three activity IDs | 8.32 (8.23 to 8.34) s | 10.36 (10.20 to 10.42) s | 28389864 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed text | none | 10.51 (10.47 to 10.74) s | 18.98 (18.89 to 19.67) s | 54453820 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed text | Content | 10.59 (10.48 to 10.72) s | 19.52 (18.88 to 19.59) s | 54453820 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed text | the three activity IDs | 10.74 (10.55 to 11.02) s | 19.45 (19.16 to 20.08) s | 54453820 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed binary | none | 6.98 (6.90 to 7.22) s | 8.77 (8.59 to 8.89) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed binary | Content | 7.03 (6.89 to 7.20) s | 8.59 (8.53 to 8.66) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed binary | the three activity IDs | 7.17 (6.90 to 7.21) s | 8.69 (8.47 to 8.92) s | 15417860 | 2000000 |
| awmd: 1-sales.mdx | scoot, compressed text | none | 2.20 (2.19 to 2.21) s | 2.20 (2.17 to 2.20) s | 5032324 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed text | Content | 2.24 (2.20 to 2.29) s | 2.25 (2.20 to 2.28) s | 5032320 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed text | the three activity IDs | 2.24 (2.23 to 2.25) s | 2.23 (2.23 to 2.25) s | 5032320 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed binary | none | 1.80 (1.80 to 1.80) s | 1.80 (1.80 to 1.81) s | 1741852 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed binary | Content | 1.80 (1.79 to 1.81) s | 1.80 (1.80 to 1.81) s | 1741852 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed binary | the three activity IDs | 1.80 (1.79 to 1.81) s | 1.80 (1.78 to 1.80) s | 1741852 | 60391 |
| awmd: 2-sparse.mdx | scoot, compressed text | none | 11.43 (11.31 to 11.51) s | 14.05 (13.73 to 14.06) s | 13622124 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed text | Content | 11.37 (11.35 to 11.53) s | 13.84 (13.81 to 13.91) s | 13622124 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed text | the three activity IDs | 11.42 (11.33 to 11.49) s | 13.91 (13.80 to 13.91) s | 13622124 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed binary | none | 10.75 (10.72 to 10.78) s | 11.31 (11.28 to 11.33) s | 6648176 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed binary | Content | 10.82 (10.70 to 10.86) s | 11.38 (11.36 to 11.41) s | 6648176 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed binary | the three activity IDs | 10.74 (10.69 to 10.75) s | 11.31 (11.25 to 11.34) s | 6648176 | 683908 |

## The types the driver handed over, by count of cells (first read)

- benchmd: 1-dense.mdx, ADOMD.NET on .NET 8: System.Decimal: 2000000, System.Int32: 4000000, System.String: 4000000
- benchmd: 1-dense.mdx, ADOMD.NET on .NET Framework: System.Decimal: 2000000, System.Int32: 4000000, System.String: 4000000
- benchmd: 2-sparse.mdx, ADOMD.NET on .NET 8: System.Decimal: 500000, System.Int32: 1000000, System.String: 6000000, null: 4500000
- benchmd: 2-sparse.mdx, ADOMD.NET on .NET Framework: System.Decimal: 500000, System.Int32: 1000000, System.String: 6000000, null: 4500000
- awmd: 1-sales.mdx, ADOMD.NET on .NET 8: System.Decimal: 181173, System.Int32: 60391, System.String: 181173
- awmd: 1-sales.mdx, ADOMD.NET on .NET Framework: System.Decimal: 181173, System.Int32: 60391, System.String: 181173
- awmd: 2-sparse.mdx, ADOMD.NET on .NET 8: System.Decimal: 89468, System.Int32: 44734, System.String: 1367816, null: 1917522
- awmd: 2-sparse.mdx, ADOMD.NET on .NET Framework: System.Decimal: 89468, System.Int32: 44734, System.String: 1367816, null: 1917522
- awmd: 5-customers.dax, ADOMD.NET on .NET 8: System.DateTime: 36968, System.Decimal: 18484, System.Int64: 73936, System.String: 609972
- awmd: 5-customers.dax, ADOMD.NET on .NET Framework: System.DateTime: 36968, System.Decimal: 18484, System.Int64: 73936, System.String: 609972
