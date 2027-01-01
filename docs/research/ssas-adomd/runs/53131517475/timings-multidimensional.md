Run 53131517475, multidimensional: INTEL(R) XEON(R) PLATINUM 8573C, 4 cores, 16 GB; commit dabb64bde329ddd47baca04f9f828760895b28cc.

- ADOMD.NET on .NET 8: .NET 8.0.34; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
- ADOMD.NET on .NET Framework: .NET Framework 4.8.9366.0; Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)

## The counted rounds: a process a read, rows dropped

| statement | rows × columns | arm | time, middle (least to most) | over the driver on .NET 8, by round | over scoot 0.3.2, by round | first row | reader's CPU | peak working set | server's CPU | received |
|---|---|---|---|---|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | 2000000 × 5 | ADOMD.NET on .NET 8 | 20.02 (19.62 to 20.17) s |  | 0.97 (0.96 to 1.00) | 2.21 s | 18.33 (17.94 to 18.44) s | 124 MiB | 18.77 (18.55 to 19.00) s | 119.9 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | ADOMD.NET on .NET Framework | 31.62 (31.55 to 32.01) s | 1.59 (1.57 to 1.61) | 1.55 (1.53 to 1.59) | 2.27 s | 29.61 (29.56 to 30.02) s | 37 MiB | 18.44 (18.05 to 18.70) s | 119.9 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | scoot 0.3.2, text | 20.45 (20.14 to 20.68) s | 1.03 (1.00 to 1.04) |  | 2.07 s | 16.70 (16.59 to 17.08) s | 15 MiB | 28.81 (28.64 to 29.50) s | 1403.4 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | scoot, compressed text | 13.19 (12.97 to 13.22) s | 0.66 (0.65 to 0.67) | 0.65 (0.63 to 0.66) | 2.06 s | 10.48 (10.27 to 11.05) s | 15 MiB | 21.56 (20.83 to 21.98) s | 119.9 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | scoot, binary | 8.32 (8.27 to 8.51) s | 0.42 (0.41 to 0.42) | 0.41 (0.40 to 0.41) | 2.07 s | 2.19 (1.98 to 2.47) s | 14 MiB | 10.69 (10.56 to 10.83) s | 102.9 MiB |
| benchmd: 1-dense.mdx | 2000000 × 5 | scoot, compressed binary | 8.09 (8.01 to 8.15) s | 0.40 (0.40 to 0.41) | 0.40 (0.39 to 0.40) | 2.09 s | 1.86 (1.73 to 2.05) s | 14 MiB | 9.92 (9.81 to 10.03) s | 27.1 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | ADOMD.NET on .NET 8 | 14.75 (14.27 to 15.08) s |  | 0.85 (0.81 to 0.86) | 0.35 s | 14.91 (14.45 to 15.20) s | 125 MiB | 16.47 (16.28 to 16.77) s | 51.9 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | ADOMD.NET on .NET Framework | 23.61 (23.25 to 23.66) s | 1.59 (1.56 to 1.65) | 1.34 (1.33 to 1.36) | 0.42 s | 23.44 (23.09 to 23.52) s | 37 MiB | 16.25 (15.72 to 16.56) s | 51.9 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | scoot 0.3.2, text | 17.52 (17.35 to 17.67) s | 1.18 (1.17 to 1.23) |  | 0.21 s | 14.05 (13.72 to 14.41) s | 15 MiB | 28.61 (28.12 to 28.98) s | 1264.2 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | scoot, compressed text | 9.73 (9.68 to 9.75) s | 0.66 (0.65 to 0.68) | 0.56 (0.55 to 0.56) | 0.21 s | 8.66 (8.33 to 8.94) s | 15 MiB | 17.81 (17.62 to 17.86) s | 51.9 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | scoot, binary | 6.82 (6.68 to 7.02) s | 0.46 (0.44 to 0.49) | 0.39 (0.38 to 0.40) | 0.21 s | 1.75 (1.55 to 1.81) s | 14 MiB | 8.97 (8.77 to 9.14) s | 73.5 MiB |
| benchmd: 2-sparse.mdx | 2000000 × 6 | scoot, compressed binary | 6.50 (6.47 to 6.53) s | 0.44 (0.43 to 0.45) | 0.37 (0.37 to 0.38) | 0.21 s | 1.52 (1.27 to 1.69) s | 14 MiB | 8.12 (8.09 to 8.25) s | 14.7 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | ADOMD.NET on .NET 8 | 3.76 (3.71 to 3.85) s |  | 1.36 (1.35 to 1.40) | 2.00 s | 2.31 (2.14 to 2.34) s | 125 MiB | 2.36 (2.33 to 2.38) s | 4.8 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | ADOMD.NET on .NET Framework | 3.32 (3.28 to 3.42) s | 0.88 (0.85 to 0.92) | 1.19 (1.18 to 1.25) | 2.06 s | 1.52 (1.48 to 1.61) s | 37 MiB | 2.30 (2.28 to 2.42) s | 4.8 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | scoot 0.3.2, text | 2.76 (2.73 to 2.78) s | 0.74 (0.71 to 0.74) |  | 1.86 s | 0.91 (0.86 to 0.94) s | 14 MiB | 2.84 (2.77 to 2.97) s | 76.0 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | scoot, compressed text | 2.40 (2.34 to 2.43) s | 0.64 (0.62 to 0.64) | 0.87 (0.84 to 0.88) | 1.86 s | 0.45 (0.34 to 0.53) s | 14 MiB | 2.39 (2.34 to 2.42) s | 4.8 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | scoot, binary | 1.98 (1.97 to 1.99) s | 0.53 (0.52 to 0.54) | 0.72 (0.71 to 0.73) | 1.87 s | 0.14 (0.09 to 0.17) s | 13 MiB | 1.97 (1.94 to 2.00) s | 9.2 MiB |
| awmd: 1-sales.mdx | 60391 × 7 | scoot, compressed binary | 1.95 (1.93 to 1.97) s | 0.52 (0.51 to 0.53) | 0.70 (0.70 to 0.72) | 1.87 s | 0.12 (0.09 to 0.19) s | 12 MiB | 1.95 (1.94 to 1.97) s | 1.7 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | ADOMD.NET on .NET 8 | 12.35 (12.32 to 12.54) s |  | 0.95 (0.93 to 0.95) | 1.22 s | 5.44 (5.25 to 5.59) s | 124 MiB | 14.41 (14.34 to 14.48) s | 13.0 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | ADOMD.NET on .NET Framework | 12.61 (12.49 to 13.24) s | 1.02 (1.01 to 1.06) | 0.96 (0.94 to 1.01) | 1.30 s | 6.38 (6.08 to 6.53) s | 37 MiB | 14.52 (14.30 to 14.98) s | 13.0 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | scoot 0.3.2, text | 13.11 (13.01 to 13.26) s | 1.06 (1.05 to 1.08) |  | 1.09 s | 3.97 (3.66 to 4.14) s | 15 MiB | 18.03 (17.83 to 18.47) s | 311.6 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | scoot, compressed text | 11.96 (11.85 to 12.02) s | 0.96 (0.96 to 0.97) | 0.91 (0.89 to 0.92) | 1.08 s | 2.16 (2.02 to 2.34) s | 14 MiB | 14.31 (14.14 to 14.45) s | 13.0 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | scoot, binary | 11.41 (11.38 to 11.59) s | 0.92 (0.92 to 0.94) | 0.87 (0.86 to 0.89) | 1.08 s | 0.70 (0.61 to 0.72) s | 14 MiB | 12.22 (12.17 to 12.48) s | 40.2 MiB |
| awmd: 2-sparse.mdx | 683908 × 5 | scoot, compressed binary | 11.27 (11.23 to 11.36) s | 0.91 (0.90 to 0.92) | 0.86 (0.85 to 0.87) | 1.09 s | 0.61 (0.45 to 0.64) s | 14 MiB | 11.84 (11.78 to 12.00) s | 6.3 MiB |
| awmd: 5-customers.dax | 18484 × 40 | ADOMD.NET on .NET 8 | 1.94 (1.93 to 1.99) s |  | 1.52 (1.52 to 1.58) | 0.15 s | 2.20 (2.20 to 2.28) s | 126 MiB | 0.72 (0.70 to 0.81) s | 9.7 MiB |
| awmd: 5-customers.dax | 18484 × 40 | ADOMD.NET on .NET Framework | 2.00 (1.98 to 2.02) s | 1.02 (1.02 to 1.04) | 1.57 (1.55 to 1.61) | 0.23 s | 2.03 (2.00 to 2.09) s | 37 MiB | 0.75 (0.72 to 0.80) s | 9.7 MiB |
| awmd: 5-customers.dax | 18484 × 40 | scoot 0.3.2, text | 1.27 (1.26 to 1.28) s | 0.66 (0.63 to 0.66) |  | 0.02 s | 0.88 (0.78 to 0.89) s | 14 MiB | 1.30 (1.28 to 1.38) s | 71.5 MiB |
| awmd: 5-customers.dax | 18484 × 40 | scoot, compressed text | 0.79 (0.78 to 0.86) s | 0.41 (0.40 to 0.43) | 0.62 (0.61 to 0.68) | 0.02 s | 0.50 (0.42 to 0.62) s | 14 MiB | 0.81 (0.81 to 0.88) s | 9.7 MiB |
| awmd: 5-customers.dax | 18484 × 40 | scoot, binary | 0.39 (0.38 to 0.40) s | 0.20 (0.20 to 0.20) | 0.30 (0.30 to 0.32) | 0.02 s | 0.36 (0.34 to 0.38) s | 13 MiB | 0.39 (0.38 to 0.39) s | 13.6 MiB |
| awmd: 5-customers.dax | 18484 × 40 | scoot, compressed binary | 0.34 (0.34 to 0.34) s | 0.17 (0.17 to 0.17) | 0.26 (0.26 to 0.27) | 0.02 s | 0.30 (0.27 to 0.34) s | 13 MiB | 0.34 (0.33 to 0.34) s | 3.3 MiB |

## Through the relay, which counts: one read an arm

| statement | arm | to the client | to the server | connections | scoot's own count, received and sent | time through the relay | time direct, middle |
|---|---|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | ADOMD.NET on .NET 8 | 125681200 | 6052 | 1 |  | 22.76 s | 20.02 s |
| benchmd: 1-dense.mdx | ADOMD.NET on .NET Framework | 125681200 | 6060 | 1 |  | 33.98 s | 31.62 s |
| benchmd: 1-dense.mdx | scoot 0.3.2, text | 1471622644 | 2568 | 1 | 1471622644 and 2568 | 24.62 s | 20.45 s |
| benchmd: 1-dense.mdx | scoot, compressed text | 125672664 | 2568 | 1 | 125672664 and 2568 | 13.57 s | 13.19 s |
| benchmd: 1-dense.mdx | scoot, binary | 107855536 | 2568 | 1 | 107855536 and 2568 | 8.39 s | 8.32 s |
| benchmd: 1-dense.mdx | scoot, compressed binary | 28389864 | 2568 | 1 | 28389864 and 2568 | 8.04 s | 8.09 s |
| benchmd: 2-sparse.mdx | ADOMD.NET on .NET 8 | 54462356 | 6080 | 1 |  | 16.94 s | 14.75 s |
| benchmd: 2-sparse.mdx | ADOMD.NET on .NET Framework | 54462356 | 6088 | 1 |  | 26.07 s | 23.61 s |
| benchmd: 2-sparse.mdx | scoot 0.3.2, text | 1325571124 | 2592 | 1 | 1325571124 and 2592 | 20.16 s | 17.52 s |
| benchmd: 2-sparse.mdx | scoot, compressed text | 54453820 | 2592 | 1 | 54453820 and 2592 | 9.87 s | 9.73 s |
| benchmd: 2-sparse.mdx | scoot, binary | 77054668 | 2592 | 1 | 77054668 and 2592 | 6.92 s | 6.82 s |
| benchmd: 2-sparse.mdx | scoot, compressed binary | 15417860 | 2592 | 1 | 15417860 and 2592 | 6.70 s | 6.50 s |
| awmd: 1-sales.mdx | ADOMD.NET on .NET 8 | 5040852 | 6172 | 1 |  | 5.67 s | 3.76 s |
| awmd: 1-sales.mdx | ADOMD.NET on .NET Framework | 5040852 | 6176 | 1 |  | 5.35 s | 3.32 s |
| awmd: 1-sales.mdx | scoot 0.3.2, text | 79640696 | 2696 | 1 | 79640696 and 2696 | 3.02 s | 2.76 s |
| awmd: 1-sales.mdx | scoot, compressed text | 5032320 | 2696 | 1 | 5032320 and 2696 | 2.44 s | 2.40 s |
| awmd: 1-sales.mdx | scoot, binary | 9643044 | 2696 | 1 | 9643044 and 2696 | 2.03 s | 1.98 s |
| awmd: 1-sales.mdx | scoot, compressed binary | 1741852 | 2696 | 1 | 1741852 and 2696 | 1.95 s | 1.95 s |
| awmd: 2-sparse.mdx | ADOMD.NET on .NET 8 | 13630656 | 6104 | 1 |  | 14.60 s | 12.35 s |
| awmd: 2-sparse.mdx | ADOMD.NET on .NET Framework | 13630656 | 6104 | 1 |  | 14.75 s | 12.61 s |
| awmd: 2-sparse.mdx | scoot 0.3.2, text | 326746216 | 2628 | 1 | 326746216 and 2628 | 13.21 s | 13.11 s |
| awmd: 2-sparse.mdx | scoot, compressed text | 13622124 | 2628 | 1 | 13622124 and 2628 | 12.03 s | 11.96 s |
| awmd: 2-sparse.mdx | scoot, binary | 42136920 | 2628 | 1 | 42136920 and 2628 | 11.52 s | 11.41 s |
| awmd: 2-sparse.mdx | scoot, compressed binary | 6648176 | 2628 | 1 | 6648176 and 2628 | 11.35 s | 11.27 s |
| awmd: 5-customers.dax | ADOMD.NET on .NET 8 | 10164912 | 5872 | 1 |  | 4.05 s | 1.94 s |
| awmd: 5-customers.dax | ADOMD.NET on .NET Framework | 10164912 | 5872 | 1 |  | 4.23 s | 2.00 s |
| awmd: 5-customers.dax | scoot 0.3.2, text | 74994252 | 2396 | 1 | 74994252 and 2396 | 1.40 s | 1.27 s |
| awmd: 5-customers.dax | scoot, compressed text | 10156380 | 2396 | 1 | 10156380 and 2396 | 0.86 s | 0.79 s |
| awmd: 5-customers.dax | scoot, binary | 14228312 | 2396 | 1 | 14228312 and 2396 | 0.43 s | 0.39 s |
| awmd: 5-customers.dax | scoot, compressed binary | 3486628 | 2396 | 1 | 3486628 and 2396 | 0.38 s | 0.34 s |

## The driver's own settings, on .NET 8, beside the rounds

| statement | setting | reads | time, middle (least to most) | server's CPU | reader's CPU |
|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | as it comes (the counted rounds) | 5 | 20.02 (19.62 to 20.17) s | 18.77 (18.55 to 19.00) s | 18.33 (17.94 to 18.44) s |
| benchmd: 1-dense.mdx | `Protocol Format=XML` | 3 | 20.12 (19.86 to 20.23) s | 18.45 (18.28 to 18.62) s | 18.41 (18.20 to 18.59) s |
| benchmd: 1-dense.mdx | `Transport Compression=None` | 3 | 29.05 (28.94 to 29.16) s | 29.09 (28.91 to 29.23) s | 27.36 (27.16 to 27.50) s |
| benchmd: 1-dense.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 29.10 (29.01 to 29.20) s | 28.72 (28.56 to 29.50) s | 27.41 (27.33 to 27.45) s |
| benchmd: 2-sparse.mdx | as it comes (the counted rounds) | 5 | 14.75 (14.27 to 15.08) s | 16.47 (16.28 to 16.77) s | 14.91 (14.45 to 15.20) s |
| benchmd: 2-sparse.mdx | `Protocol Format=XML` | 3 | 14.57 (14.24 to 15.20) s | 16.09 (15.81 to 16.77) s | 14.75 (14.36 to 15.41) s |
| benchmd: 2-sparse.mdx | `Transport Compression=None` | 3 | 23.29 (22.95 to 23.37) s | 25.67 (25.58 to 25.86) s | 23.45 (23.11 to 23.47) s |
| benchmd: 2-sparse.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 23.37 (23.27 to 23.83) s | 25.56 (25.27 to 25.98) s | 23.47 (23.39 to 23.98) s |
| awmd: 1-sales.mdx | as it comes (the counted rounds) | 5 | 3.76 (3.71 to 3.85) s | 2.36 (2.33 to 2.38) s | 2.31 (2.14 to 2.34) s |
| awmd: 1-sales.mdx | `Protocol Format=XML` | 3 | 3.87 (3.71 to 3.91) s | 2.31 (2.28 to 2.36) s | 2.36 (2.19 to 2.44) s |
| awmd: 1-sales.mdx | `Transport Compression=None` | 3 | 4.19 (4.19 to 4.20) s | 2.88 (2.81 to 2.94) s | 2.69 (2.67 to 2.70) s |
| awmd: 1-sales.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 4.21 (4.20 to 4.22) s | 2.94 (2.86 to 2.97) s | 2.69 (2.69 to 2.75) s |
| awmd: 2-sparse.mdx | as it comes (the counted rounds) | 5 | 12.35 (12.32 to 12.54) s | 14.41 (14.34 to 14.48) s | 5.44 (5.25 to 5.59) s |
| awmd: 2-sparse.mdx | `Protocol Format=XML` | 3 | 12.45 (12.39 to 12.46) s | 14.45 (14.45 to 14.47) s | 5.59 (5.14 to 5.67) s |
| awmd: 2-sparse.mdx | `Transport Compression=None` | 3 | 13.52 (13.48 to 13.64) s | 17.33 (17.30 to 17.38) s | 7.92 (7.58 to 7.97) s |
| awmd: 2-sparse.mdx | `Protocol Format=XML;Transport Compression=None` | 3 | 13.47 (13.46 to 13.52) s | 17.36 (17.23 to 17.50) s | 7.77 (7.75 to 7.89) s |
| awmd: 5-customers.dax | as it comes (the counted rounds) | 3 | 1.94 (1.93 to 1.99) s | 0.72 (0.70 to 0.81) s | 2.20 (2.20 to 2.28) s |
| awmd: 5-customers.dax | `Protocol Format=XML` | 1 | 2.03 s | 0.83 s | 2.33 s |
| awmd: 5-customers.dax | `Transport Compression=None` | 1 | 2.44 s | 1.22 s | 2.73 s |
| awmd: 5-customers.dax | `Protocol Format=XML;Transport Compression=None` | 1 | 2.36 s | 1.28 s | 2.72 s |

## What a fresh process costs the driver

| statement | arm | first read in the process | second read in the same process | around the process, less its own clock (middle of the counted) |
|---|---|---|---|---|
| benchmd: 1-dense.mdx | ADOMD.NET on .NET 8 | 20.22 s | 18.80 s | 0.22 s |
| benchmd: 1-dense.mdx | ADOMD.NET on .NET Framework | 31.80 s | 31.96 s | 0.20 s |
| benchmd: 1-dense.mdx | scoot 0.3.2, text | | | 0.01 s |
| benchmd: 1-dense.mdx | scoot, compressed text | | | 0.01 s |
| benchmd: 1-dense.mdx | scoot, binary | | | 0.01 s |
| benchmd: 1-dense.mdx | scoot, compressed binary | | | 0.01 s |
| benchmd: 2-sparse.mdx | ADOMD.NET on .NET 8 | 14.63 s | 13.93 s | 0.21 s |
| benchmd: 2-sparse.mdx | ADOMD.NET on .NET Framework | 23.49 s | 22.97 s | 0.19 s |
| benchmd: 2-sparse.mdx | scoot 0.3.2, text | | | 0.01 s |
| benchmd: 2-sparse.mdx | scoot, compressed text | | | 0.01 s |
| benchmd: 2-sparse.mdx | scoot, binary | | | 0.01 s |
| benchmd: 2-sparse.mdx | scoot, compressed binary | | | 0.01 s |
| awmd: 1-sales.mdx | ADOMD.NET on .NET 8 | 3.86 s | 2.56 s | 0.22 s |
| awmd: 1-sales.mdx | ADOMD.NET on .NET Framework | 3.29 s | 3.04 s | 0.20 s |
| awmd: 1-sales.mdx | scoot 0.3.2, text | | | 0.02 s |
| awmd: 1-sales.mdx | scoot, compressed text | | | 0.01 s |
| awmd: 1-sales.mdx | scoot, binary | | | 0.02 s |
| awmd: 1-sales.mdx | scoot, compressed binary | | | 0.02 s |
| awmd: 2-sparse.mdx | ADOMD.NET on .NET 8 | 12.51 s | 12.27 s | 0.21 s |
| awmd: 2-sparse.mdx | ADOMD.NET on .NET Framework | 12.65 s | 12.32 s | 0.20 s |
| awmd: 2-sparse.mdx | scoot 0.3.2, text | | | 0.01 s |
| awmd: 2-sparse.mdx | scoot, compressed text | | | 0.01 s |
| awmd: 2-sparse.mdx | scoot, binary | | | 0.01 s |
| awmd: 2-sparse.mdx | scoot, compressed binary | | | 0.01 s |
| awmd: 5-customers.dax | ADOMD.NET on .NET 8 | 1.99 s | 1.04 s | 0.21 s |
| awmd: 5-customers.dax | ADOMD.NET on .NET Framework | 2.09 s | 1.84 s | 0.19 s |
| awmd: 5-customers.dax | scoot 0.3.2, text | | | 0.01 s |
| awmd: 5-customers.dax | scoot, compressed text | | | 0.01 s |
| awmd: 5-customers.dax | scoot, binary | | | 0.01 s |
| awmd: 5-customers.dax | scoot, compressed binary | | | 0.01 s |

## What printing an undeclared cell costs the binary reader: compressed binary, three reads each after one not counted, turn about

| statement | not printed | printed | printed over not, by round | reader's CPU, not printed and printed |
|---|---|---|---|---|
| benchmd: 1-dense.mdx | 8.02 (8.02 to 8.17) s | 8.05 (8.02 to 8.11) s | 1.00 (0.99 to 1.00) | 1.88 s and 2.03 s |
| benchmd: 2-sparse.mdx | 6.47 (6.45 to 6.59) s | 6.51 (6.46 to 6.55) s | 1.01 (0.98 to 1.01) | 1.41 s and 1.67 s |
| awmd: 1-sales.mdx | 1.93 (1.93 to 1.94) s | 1.94 (1.93 to 1.95) s | 1.00 (1.00 to 1.01) | 0.11 s and 0.12 s |
| awmd: 2-sparse.mdx | 11.30 (11.25 to 11.32) s | 11.21 (11.20 to 11.34) s | 1.00 (0.99 to 1.00) | 0.59 s and 0.64 s |

## Properties scoot does not send today: three reads after one not counted

| statement | arm | property | time, middle (least to most) | server's CPU | received by scoot's sockets | rows |
|---|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | scoot, compressed text | none | 13.01 (13.01 to 13.23) s | 21.38 (21.38 to 22.20) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed text | Content | 13.18 (13.17 to 13.21) s | 21.66 (21.58 to 21.89) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed text | the three activity IDs | 13.17 (13.10 to 13.21) s | 21.61 (21.61 to 21.66) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed binary | none | 8.06 (7.96 to 8.14) s | 9.89 (9.78 to 9.97) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed binary | Content | 8.01 (7.99 to 8.10) s | 9.88 (9.81 to 9.95) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | scoot, compressed binary | the three activity IDs | 8.07 (8.05 to 8.10) s | 10.00 (9.97 to 10.00) s | 28389864 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed text | none | 9.72 (9.68 to 9.73) s | 18.02 (17.72 to 18.22) s | 54453820 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed text | Content | 9.71 (9.70 to 9.82) s | 18.02 (17.83 to 18.06) s | 54453824 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed text | the three activity IDs | 9.70 (9.68 to 9.77) s | 17.91 (17.64 to 17.97) s | 54453820 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed binary | none | 6.53 (6.49 to 6.67) s | 8.27 (8.17 to 8.36) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed binary | Content | 6.54 (6.48 to 6.62) s | 8.33 (8.25 to 8.38) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | scoot, compressed binary | the three activity IDs | 6.57 (6.49 to 6.59) s | 8.23 (8.14 to 8.25) s | 15417860 | 2000000 |
| awmd: 1-sales.mdx | scoot, compressed text | none | 2.35 (2.35 to 2.36) s | 2.36 (2.34 to 2.38) s | 5032324 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed text | Content | 2.38 (2.32 to 2.41) s | 2.38 (2.31 to 2.42) s | 5032320 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed text | the three activity IDs | 2.34 (2.33 to 2.36) s | 2.34 (2.33 to 2.38) s | 5032320 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed binary | none | 1.93 (1.92 to 1.94) s | 1.92 (1.92 to 1.94) s | 1741852 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed binary | Content | 1.94 (1.94 to 1.96) s | 1.94 (1.94 to 1.94) s | 1741852 | 60391 |
| awmd: 1-sales.mdx | scoot, compressed binary | the three activity IDs | 1.94 (1.93 to 1.95) s | 1.94 (1.94 to 1.94) s | 1741852 | 60391 |
| awmd: 2-sparse.mdx | scoot, compressed text | none | 11.90 (11.77 to 11.93) s | 14.17 (14.12 to 14.27) s | 13622124 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed text | Content | 11.98 (11.92 to 12.01) s | 14.27 (14.22 to 14.33) s | 13622124 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed text | the three activity IDs | 11.88 (11.84 to 11.93) s | 14.19 (14.12 to 14.22) s | 13622124 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed binary | none | 11.30 (11.28 to 11.34) s | 11.95 (11.88 to 11.97) s | 6648176 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed binary | Content | 11.33 (11.27 to 11.33) s | 11.91 (11.84 to 11.95) s | 6648176 | 683908 |
| awmd: 2-sparse.mdx | scoot, compressed binary | the three activity IDs | 11.30 (11.25 to 11.34) s | 11.92 (11.89 to 11.98) s | 6648176 | 683908 |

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
