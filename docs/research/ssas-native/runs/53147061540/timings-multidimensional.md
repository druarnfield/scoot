Run 53147061540, multidimensional: AMD EPYC 7763 64-Core Processor                , 4 cores, 16 GB; commit 75b76cc8250ad052967401de3f4da4adced8a77b. MSOLAP is C:\Program Files\Microsoft Analysis Services\AS OLEDB\140\msolap.dll, version 2022.0160.0042.209 ((releases/SQL22).220906-0628)

| statement | rows | arm | reads | time, middle (least to most) | over 0.3.2 landed, by round | first row | reader's CPU | peak working set | peak commit | server's CPU |
|---|---|---|---|---|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | 2000000 | scoot 0.3.2, text, landed | 5 | 22.80 (22.56 to 22.93) s |  | 2.10 (2.04 to 2.14) s | 20.39 (20.03 to 20.64) s | 117 (117 to 117) MiB | 152 (152 to 152) MiB | 33.48 (33.11 to 33.59) s |
| benchmd: 1-dense.mdx | 2000000 | scoot, compressed text, landed | 5 | 15.21 (15.07 to 15.28) s | 0.67 (0.66 to 0.68) | 2.09 (2.04 to 2.13) s | 13.94 (13.67 to 14.09) s | 117 (117 to 118) MiB | 152 (151 to 152) MiB | 23.86 (23.78 to 24.16) s |
| benchmd: 1-dense.mdx | 2000000 | scoot, compressed binary, landed | 5 | 8.70 (8.65 to 8.74) s | 0.38 (0.38 to 0.39) | 2.08 (2.06 to 2.14) s | 3.58 (3.55 to 3.72) s | 117 (117 to 117) MiB | 152 (152 to 152) MiB | 10.70 (10.64 to 10.75) s |
| benchmd: 1-dense.mdx | 2000000 | scoot, compressed binary, rows dropped | 5 | 8.59 (8.52 to 8.69) s | 0.38 (0.38 to 0.38) | 2.08 (2.04 to 2.22) s | 2.02 (1.73 to 2.27) s | 14 (14 to 14) MiB | 51 (51 to 51) MiB | 10.75 (10.52 to 10.95) s |
| benchmd: 1-dense.mdx | 2000000 | the native provider through ADO, typed blocks, rows dropped | 5 | 15.29 (15.09 to 15.59) s | 0.67 (0.66 to 0.69) | 9.01 (8.90 to 9.39) s | 12.12 (11.86 to 12.48) s | 253 (253 to 254) MiB | 273 (273 to 274) MiB | 10.56 (10.50 to 10.97) s |
| benchmd: 1-dense.mdx | 2000000 | the native provider through OLE DB from .NET, rows dropped (it sends MDX twice) | 5 | 36.71 (36.46 to 36.91) s | 1.61 (1.60 to 1.63) | 30.98 (30.64 to 31.18) s | 32.00 (31.97 to 32.28) s | 904 (903 to 904) MiB | 901 (901 to 901) MiB | 24.27 (23.88 to 24.33) s |
| benchmd: 2-sparse.mdx | 2000000 | scoot 0.3.2, text, landed | 5 | 19.25 (19.16 to 19.43) s |  | 0.24 (0.23 to 0.24) s | 17.27 (17.17 to 17.47) s | 126 (126 to 127) MiB | 165 (164 to 165) MiB | 31.45 (31.28 to 31.62) s |
| benchmd: 2-sparse.mdx | 2000000 | scoot, compressed text, landed | 5 | 10.90 (10.80 to 11.15) s | 0.57 (0.56 to 0.58) | 0.23 (0.23 to 0.24) s | 11.64 (11.02 to 11.92) s | 127 (126 to 127) MiB | 165 (164 to 165) MiB | 20.23 (20.00 to 20.53) s |
| benchmd: 2-sparse.mdx | 2000000 | scoot, compressed binary, landed | 5 | 7.50 (7.45 to 7.53) s | 0.39 (0.39 to 0.39) | 0.24 (0.23 to 0.24) s | 3.02 (2.88 to 3.34) s | 126 (126 to 127) MiB | 165 (164 to 165) MiB | 9.31 (9.20 to 9.36) s |
| benchmd: 2-sparse.mdx | 2000000 | scoot, compressed binary, rows dropped | 5 | 7.18 (7.08 to 7.30) s | 0.37 (0.36 to 0.38) | 0.24 (0.23 to 0.24) s | 1.89 (1.56 to 1.97) s | 14 (14 to 14) MiB | 51 (50 to 51) MiB | 8.83 (8.62 to 8.89) s |
| benchmd: 2-sparse.mdx | 2000000 | the native provider through ADO, typed blocks, rows dropped | 5 | 15.00 (14.85 to 15.06) s | 0.77 (0.77 to 0.78) | 7.84 (7.73 to 7.91) s | 12.44 (12.05 to 12.48) s | 288 (288 to 289) MiB | 308 (308 to 309) MiB | 9.08 (8.98 to 9.25) s |
| benchmd: 2-sparse.mdx | 2000000 | the native provider through OLE DB from .NET, rows dropped (it sends MDX twice) | 5 | 27.73 (26.85 to 27.89) s | 1.44 (1.38 to 1.46) | 22.11 (21.31 to 22.25) s | 22.98 (21.89 to 23.34) s | 533 (532 to 533) MiB | 556 (529 to 556) MiB | 19.25 (18.55 to 19.41) s |

## What the provider sends with a statement, tried on scoot: three reads after one not counted, rows dropped

| statement | arm | property | time, middle (least to most) | server's CPU | received by scoot's sockets | rows |
|---|---|---|---|---|---|---|
| benchmd: 1-dense.mdx | xpress dropped | DbpropMsmdFlattened2 false | 14.78 (14.71 to 14.80) s | 23.55 (23.47 to 23.97) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | xpress dropped | DbpropMsmdFlattened2 true | 14.81 (14.72 to 14.86) s | 23.39 (22.94 to 23.47) s | 125672668 | 2000000 |
| benchmd: 1-dense.mdx | xpress dropped | DbpropMsmdOptimizeResponse 1 | 14.75 (14.68 to 14.77) s | 23.28 (23.25 to 23.41) s | 125672668 | 2000000 |
| benchmd: 1-dense.mdx | xpress dropped | DbpropMsmdOptimizeResponse 9 | 14.88 (14.76 to 14.93) s | 23.81 (23.27 to 24.06) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | xpress dropped | Timeout 30 | 14.92 (14.68 to 14.96) s | 23.88 (23.50 to 24.03) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | xpress dropped | all four the provider sends | 14.88 (14.88 to 14.91) s | 24.02 (23.78 to 24.12) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | xpress dropped | none | 14.78 (14.72 to 14.82) s | 23.50 (23.23 to 23.64) s | 125672664 | 2000000 |
| benchmd: 1-dense.mdx | sx-xpress dropped | DbpropMsmdFlattened2 false | 8.54 (8.51 to 8.54) s | 10.55 (10.50 to 10.72) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | sx-xpress dropped | DbpropMsmdFlattened2 true | 8.62 (8.49 to 8.66) s | 10.62 (10.38 to 10.72) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | sx-xpress dropped | DbpropMsmdOptimizeResponse 1 | 8.65 (8.42 to 8.92) s | 10.75 (10.45 to 10.86) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | sx-xpress dropped | DbpropMsmdOptimizeResponse 9 | 8.60 (8.57 to 8.67) s | 10.59 (10.47 to 10.69) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | sx-xpress dropped | Timeout 30 | 8.58 (8.51 to 8.62) s | 10.52 (10.47 to 10.53) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | sx-xpress dropped | all four the provider sends | 8.51 (8.47 to 8.57) s | 10.53 (10.44 to 10.81) s | 28389864 | 2000000 |
| benchmd: 1-dense.mdx | sx-xpress dropped | none | 8.61 (8.56 to 8.69) s | 10.52 (10.45 to 10.78) s | 28389864 | 2000000 |
| benchmd: 2-sparse.mdx | xpress dropped | DbpropMsmdFlattened2 false | 10.73 (10.52 to 10.81) s | 19.69 (19.34 to 19.80) s | 54453824 | 2000000 |
| benchmd: 2-sparse.mdx | xpress dropped | DbpropMsmdFlattened2 true | 10.63 (10.58 to 10.84) s | 19.59 (19.53 to 19.88) s | 54453820 | 2000000 |
| benchmd: 2-sparse.mdx | xpress dropped | DbpropMsmdOptimizeResponse 1 | 10.69 (10.65 to 10.92) s | 19.58 (19.56 to 20.22) s | 54453820 | 2000000 |
| benchmd: 2-sparse.mdx | xpress dropped | DbpropMsmdOptimizeResponse 9 | 10.78 (10.71 to 10.96) s | 19.86 (19.44 to 19.97) s | 54453824 | 2000000 |
| benchmd: 2-sparse.mdx | xpress dropped | Timeout 30 | 10.64 (10.59 to 10.68) s | 19.56 (19.16 to 19.70) s | 54453820 | 2000000 |
| benchmd: 2-sparse.mdx | xpress dropped | all four the provider sends | 10.94 (10.76 to 11.03) s | 19.97 (19.52 to 20.05) s | 54453820 | 2000000 |
| benchmd: 2-sparse.mdx | xpress dropped | none | 10.82 (10.76 to 10.90) s | 19.75 (19.62 to 20.02) s | 54453824 | 2000000 |
| benchmd: 2-sparse.mdx | sx-xpress dropped | DbpropMsmdFlattened2 false | 7.40 (7.23 to 7.43) s | 9.00 (8.77 to 9.11) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | sx-xpress dropped | DbpropMsmdFlattened2 true | 7.24 (7.09 to 7.37) s | 8.92 (8.75 to 8.95) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | sx-xpress dropped | DbpropMsmdOptimizeResponse 1 | 7.21 (7.20 to 7.22) s | 8.97 (8.86 to 8.97) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | sx-xpress dropped | DbpropMsmdOptimizeResponse 9 | 7.27 (7.16 to 7.30) s | 8.91 (8.86 to 8.92) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | sx-xpress dropped | Timeout 30 | 7.20 (7.13 to 7.28) s | 8.94 (8.77 to 8.95) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | sx-xpress dropped | all four the provider sends | 7.14 (7.13 to 7.29) s | 8.81 (8.67 to 8.88) s | 15417860 | 2000000 |
| benchmd: 2-sparse.mdx | sx-xpress dropped | none | 7.18 (7.12 to 7.26) s | 8.72 (8.67 to 8.78) s | 15417860 | 2000000 |

The rows landed, by the read that is not counted (DuckDB's digest of the extract table, which does not depend on the rows' order):

- benchmd: 1-dense.mdx: scoot 0.3.2, text, landed: 2000000 rows, 18446576798768013834541571; scoot, compressed text, landed: 2000000 rows, 18446576798768013834541571; scoot, compressed binary, landed: 2000000 rows, 18446576798768013834541571
- benchmd: 2-sparse.mdx: scoot 0.3.2, text, landed: 2000000 rows, 18430347966470718565876300; scoot, compressed text, landed: 2000000 rows, 18430347966470718565876300; scoot, compressed binary, landed: 2000000 rows, 18430347966470718565876300
