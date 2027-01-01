The server's CPU is read: msmdsrv has used 136.09 s so far.

## tabular: the read end to end, the client alone, 5 rounds after one not counted

| statement | rows | arm | time, middle (least to most) | over text, middle of the rounds (least to most) | server's CPU, middle (least to most) |
|---|---|---|---|---|---|
| dax-wide | 150000 | text | 1.24 (1.23 to 1.26) s |  | 1.14 (1.14 to 1.20) s |
| dax-wide | 150000 | compressed text | 1.10 (1.10 to 1.12) s | 0.89 (0.88 to 0.90) | 1.03 (1.02 to 1.09) s |
| dax-wide | 150000 | binary | 0.64 (0.63 to 0.64) s | 0.51 (0.51 to 0.52) | 0.64 (0.61 to 0.66) s |
| dax-wide | 150000 | compressed binary | 0.63 (0.61 to 0.63) s | 0.50 (0.49 to 0.51) | 0.61 (0.58 to 0.64) s |
| mdx-grid | 1000000 | text | 16.82 (16.59 to 16.84) s |  | 17.61 (17.27 to 17.69) s |
| mdx-grid | 1000000 | compressed text | 11.55 (11.32 to 11.92) s | 0.69 (0.67 to 0.71) | 12.17 (11.59 to 12.64) s |
| mdx-grid | 1000000 | binary | 8.55 (8.27 to 8.66) s | 0.51 (0.49 to 0.51) | 9.05 (8.88 to 9.22) s |
| mdx-grid | 1000000 | compressed binary | 7.96 (7.91 to 8.02) s | 0.47 (0.47 to 0.48) | 8.09 (8.00 to 8.33) s |
| mdx-sparse | 1000000 | text | 15.35 (14.91 to 15.70) s |  | 15.39 (15.02 to 15.80) s |
| mdx-sparse | 1000000 | compressed text | 11.78 (11.54 to 11.94) s | 0.75 (0.74 to 0.80) | 12.45 (12.19 to 12.70) s |
| mdx-sparse | 1000000 | binary | 9.95 (9.93 to 10.17) s | 0.65 (0.63 to 0.68) | 10.31 (10.05 to 11.11) s |
| mdx-sparse | 1000000 | compressed binary | 9.66 (9.38 to 10.08) s | 0.63 (0.62 to 0.65) | 9.78 (9.47 to 10.38) s |
| dax-fact | 400000 | text | 3.26 (3.20 to 3.41) s |  | 3.44 (3.33 to 3.50) s |
| dax-fact | 400000 | compressed text | 2.48 (2.39 to 2.53) s | 0.76 (0.70 to 0.78) | 2.48 (2.42 to 2.53) s |
| dax-fact | 400000 | binary | 1.27 (1.22 to 1.32) s | 0.38 (0.37 to 0.41) | 1.31 (1.23 to 1.38) s |
| dax-fact | 400000 | compressed binary | 1.05 (1.02 to 1.07) s | 0.32 (0.30 to 0.33) | 1.06 (1.05 to 1.14) s |
