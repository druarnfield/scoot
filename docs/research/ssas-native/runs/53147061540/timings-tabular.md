Run 53147061540, tabular: AMD EPYC 9V45 96-Core Processor                , 4 cores, 16 GB; commit 75b76cc8250ad052967401de3f4da4adced8a77b. MSOLAP is C:\Program Files\Microsoft Analysis Services\AS OLEDB\140\msolap.dll, version 2022.0160.0042.209 ((releases/SQL22).220906-0628)

| statement | rows | arm | reads | time, middle (least to most) | over 0.3.2 landed, by round | first row | reader's CPU | peak working set | peak commit | server's CPU |
|---|---|---|---|---|---|---|---|---|---|---|
| bench: 1-grid.mdx | 1000000 | scoot 0.3.2, text, landed | 5 | 11.68 (11.53 to 11.86) s |  | 1.06 (0.93 to 1.13) s | 3.91 (3.72 to 4.45) s | 78 (78 to 79) MiB | 108 (107 to 108) MiB | 11.62 (11.55 to 11.92) s |
| bench: 1-grid.mdx | 1000000 | scoot, compressed text, landed | 5 | 7.68 (7.55 to 7.82) s | 0.65 (0.65 to 0.66) | 1.08 (0.93 to 1.10) s | 4.14 (3.86 to 4.27) s | 78 (78 to 79) MiB | 108 (108 to 108) MiB | 7.70 (7.58 to 7.84) s |
| bench: 1-grid.mdx | 1000000 | scoot, compressed binary, landed | 5 | 5.41 (5.11 to 5.60) s | 0.46 (0.44 to 0.48) | 1.04 (0.92 to 1.23) s | 4.64 (4.36 to 4.86) s | 78 (78 to 78) MiB | 108 (108 to 108) MiB | 5.44 (5.14 to 5.77) s |
| bench: 1-grid.mdx | 1000000 | scoot, compressed binary, rows dropped | 5 | 5.34 (5.11 to 5.55) s | 0.46 (0.44 to 0.47) | 1.10 (0.93 to 1.18) s | 4.72 (4.33 to 5.03) s | 14 (14 to 14) MiB | 51 (51 to 51) MiB | 5.41 (5.19 to 5.67) s |
| bench: 1-grid.mdx | 1000000 | the native provider through ADO, typed blocks, rows dropped | 5 | 7.45 (7.36 to 7.66) s | 0.64 (0.63 to 0.65) | 5.41 (5.31 to 5.49) s | 3.30 (3.23 to 3.33) s | 162 (162 to 163) MiB | 182 (182 to 183) MiB | 5.36 (5.25 to 5.44) s |
| bench: 1-grid.mdx | 1000000 | the native provider through OLE DB from .NET, rows dropped (it sends MDX twice) | 5 | 13.99 (13.76 to 14.42) s | 1.20 (1.18 to 1.22) | 12.15 (11.93 to 12.56) s | 8.81 (8.59 to 8.97) s | 468 (468 to 468) MiB | 465 (465 to 465) MiB | 11.39 (11.27 to 11.88) s |
| bench: 3-sparse.mdx | 1000000 | scoot 0.3.2, text, landed | 5 | 10.56 (10.36 to 10.64) s |  | 3.33 (3.29 to 3.46) s | 4.17 (4.02 to 4.42) s | 78 (78 to 79) MiB | 108 (108 to 108) MiB | 10.69 (10.48 to 10.84) s |
| bench: 3-sparse.mdx | 1000000 | scoot, compressed text, landed | 5 | 7.80 (7.67 to 7.95) s | 0.74 (0.73 to 0.75) | 3.38 (3.36 to 3.46) s | 4.47 (3.92 to 4.66) s | 78 (78 to 79) MiB | 108 (108 to 108) MiB | 7.81 (7.62 to 7.98) s |
| bench: 3-sparse.mdx | 1000000 | scoot, compressed binary, landed | 5 | 6.42 (6.24 to 6.63) s | 0.61 (0.59 to 0.64) | 3.44 (3.27 to 3.47) s | 3.53 (3.50 to 3.80) s | 78 (78 to 78) MiB | 108 (108 to 108) MiB | 6.44 (6.25 to 6.64) s |
| bench: 3-sparse.mdx | 1000000 | scoot, compressed binary, rows dropped | 5 | 6.46 (6.23 to 6.60) s | 0.61 (0.60 to 0.63) | 3.38 (3.32 to 3.45) s | 3.17 (2.89 to 3.84) s | 14 (14 to 14) MiB | 50 (50 to 51) MiB | 6.53 (6.23 to 6.64) s |
| bench: 3-sparse.mdx | 1000000 | the native provider through ADO, typed blocks, rows dropped | 5 | 8.40 (8.27 to 8.51) s | 0.80 (0.79 to 0.81) | 6.47 (6.39 to 6.61) s | 2.78 (2.67 to 2.91) s | 148 (148 to 148) MiB | 165 (165 to 165) MiB | 6.45 (6.33 to 6.55) s |
| bench: 3-sparse.mdx | 1000000 | the native provider through OLE DB from .NET, rows dropped (it sends MDX twice) | 5 | 16.84 (16.59 to 17.61) s | 1.60 (1.58 to 1.67) | 15.35 (15.08 to 16.07) s | 5.08 (4.95 to 5.33) s | 246 (246 to 246) MiB | 242 (242 to 244) MiB | 15.30 (15.05 to 16.03) s |
| bench: 5-fact.dax (once) | 5000000 | scoot 0.3.2, text, landed | 1 | 29.20 s |  | 1.72 s | 28.00 s | 605 MiB | 699 MiB | 30.52 s |
| bench: 5-fact.dax (once) | 5000000 | scoot, compressed text, landed | 1 | 18.63 s | 0.64 | 0.17 s | 15.48 s | 605 MiB | 700 MiB | 18.83 s |
| bench: 5-fact.dax (once) | 5000000 | scoot, compressed binary, landed | 1 | 7.25 s | 0.25 | 0.18 s | 8.86 s | 606 MiB | 700 MiB | 7.28 s |
| bench: 5-fact.dax (once) | 5000000 | scoot, compressed binary, rows dropped | 1 | 6.43 s | 0.22 | 0.17 s | 5.08 s | 15 MiB | 51 MiB | 6.47 s |
| bench: 5-fact.dax (once) | 5000000 | the native provider through ADO, typed blocks, rows dropped | 1 | 28.06 s | 0.96 | 12.23 s | 27.64 s | 1078 MiB | 1099 MiB | 7.02 s |
| bench: 5-fact.dax (once) | 5000000 | the native provider through OLE DB from .NET, rows dropped (it sends MDX twice) | 1 | 23.36 s | 0.80 | 12.34 s | 23.17 s | 1026 MiB | 1050 MiB | 6.97 s |

## What the provider sends with a statement, tried on scoot: three reads after one not counted, rows dropped

| statement | arm | property | time, middle (least to most) | server's CPU | received by scoot's sockets | rows |
|---|---|---|---|---|---|---|
| bench: 1-grid.mdx | xpress dropped | DbpropMsmdFlattened2 false | 7.31 (7.25 to 7.71) s | 7.34 (7.34 to 7.73) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | xpress dropped | DbpropMsmdFlattened2 true | 7.37 (7.35 to 7.57) s | 7.45 (7.41 to 7.62) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | xpress dropped | DbpropMsmdOptimizeResponse 1 | 7.43 (7.26 to 7.69) s | 7.48 (7.41 to 7.72) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | xpress dropped | DbpropMsmdOptimizeResponse 9 | 7.53 (7.20 to 7.66) s | 7.59 (7.22 to 7.69) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | xpress dropped | Timeout 30 | 7.37 (7.35 to 7.58) s | 7.44 (7.42 to 7.58) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | xpress dropped | all four the provider sends | 7.54 (7.43 to 7.62) s | 7.59 (7.48 to 7.64) s | 54380220 | 1000000 |
| bench: 1-grid.mdx | xpress dropped | none | 7.31 (7.21 to 7.76) s | 7.34 (7.28 to 7.77) s | 54380224 | 1000000 |
| bench: 1-grid.mdx | sx-xpress dropped | DbpropMsmdFlattened2 false | 5.19 (4.98 to 5.20) s | 5.19 (5.11 to 5.27) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | sx-xpress dropped | DbpropMsmdFlattened2 true | 5.22 (4.94 to 5.25) s | 5.27 (4.98 to 5.38) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | sx-xpress dropped | DbpropMsmdOptimizeResponse 1 | 5.10 (5.01 to 5.25) s | 5.16 (5.11 to 5.31) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | sx-xpress dropped | DbpropMsmdOptimizeResponse 9 | 5.23 (4.94 to 5.35) s | 5.23 (4.94 to 5.38) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | sx-xpress dropped | Timeout 30 | 5.15 (4.90 to 5.26) s | 5.20 (4.94 to 5.42) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | sx-xpress dropped | all four the provider sends | 4.98 (4.94 to 5.37) s | 5.06 (5.05 to 5.62) s | 14675208 | 1000000 |
| bench: 1-grid.mdx | sx-xpress dropped | none | 5.21 (4.92 to 5.23) s | 5.27 (4.94 to 5.30) s | 14675208 | 1000000 |
| bench: 3-sparse.mdx | xpress dropped | DbpropMsmdFlattened2 false | 7.88 (7.60 to 7.90) s | 7.89 (7.59 to 7.91) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | xpress dropped | DbpropMsmdFlattened2 true | 7.66 (7.51 to 7.97) s | 7.67 (7.58 to 8.03) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | xpress dropped | DbpropMsmdOptimizeResponse 1 | 7.74 (7.51 to 7.85) s | 7.75 (7.50 to 7.86) s | 21171472 | 1000000 |
| bench: 3-sparse.mdx | xpress dropped | DbpropMsmdOptimizeResponse 9 | 7.87 (7.47 to 7.94) s | 7.86 (7.47 to 7.92) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | xpress dropped | Timeout 30 | 7.69 (7.46 to 7.73) s | 7.72 (7.45 to 7.72) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | xpress dropped | all four the provider sends | 7.81 (7.50 to 7.98) s | 7.80 (7.52 to 7.98) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | xpress dropped | none | 7.75 (7.58 to 8.05) s | 7.81 (7.56 to 8.08) s | 21171468 | 1000000 |
| bench: 3-sparse.mdx | sx-xpress dropped | DbpropMsmdFlattened2 false | 6.49 (6.32 to 6.58) s | 6.50 (6.31 to 6.59) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | sx-xpress dropped | DbpropMsmdFlattened2 true | 6.29 (6.26 to 6.50) s | 6.30 (6.25 to 6.50) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | sx-xpress dropped | DbpropMsmdOptimizeResponse 1 | 6.49 (6.45 to 6.52) s | 6.52 (6.48 to 6.56) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | sx-xpress dropped | DbpropMsmdOptimizeResponse 9 | 6.44 (6.42 to 6.57) s | 6.44 (6.42 to 6.56) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | sx-xpress dropped | Timeout 30 | 6.48 (6.29 to 6.48) s | 6.48 (6.31 to 6.53) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | sx-xpress dropped | all four the provider sends | 6.46 (6.46 to 6.46) s | 6.45 (6.44 to 6.50) s | 7026180 | 1000000 |
| bench: 3-sparse.mdx | sx-xpress dropped | none | 6.41 (6.28 to 6.61) s | 6.41 (6.27 to 6.64) s | 7026180 | 1000000 |

The rows landed, by the read that is not counted (DuckDB's digest of the extract table, which does not depend on the rows' order):

- bench: 1-grid.mdx: scoot 0.3.2, text, landed: 1000000 rows, 9219791251083585080540574; scoot, compressed text, landed: 1000000 rows, 9219791251083585080540574; scoot, compressed binary, landed: 1000000 rows, 9219791251083585080540574
- bench: 3-sparse.mdx: scoot 0.3.2, text, landed: 1000000 rows, 9222523839180854429985121; scoot, compressed text, landed: 1000000 rows, 9222523839180854429985121; scoot, compressed binary, landed: 1000000 rows, 9222523839180854429985121
