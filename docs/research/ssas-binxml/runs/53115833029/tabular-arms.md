## tabular: the read end to end, the client alone, 5 rounds after one not counted

| statement | rows | arm | time, middle (least to most) | over text, middle of the rounds (least to most) | server's CPU, middle (least to most) |
|---|---|---|---|---|---|
| dax-wide | 150000 | text | 1.50 (1.48 to 1.51) s |  | 0.00 (0.00 to 0.00) s |
| dax-wide | 150000 | compressed text | 1.23 (1.19 to 1.24) s | 0.82 (0.80 to 0.83) | 0.00 (0.00 to 0.00) s |
| dax-wide | 150000 | binary | 0.73 (0.71 to 0.74) s | 0.49 (0.48 to 0.49) | 0.00 (0.00 to 0.00) s |
| dax-wide | 150000 | compressed binary | 0.69 (0.67 to 0.70) s | 0.45 (0.45 to 0.47) | 0.00 (0.00 to 0.00) s |
| mdx-grid | 1000000 | text | 21.76 (21.60 to 21.82) s |  | 0.00 (0.00 to 0.00) s |
| mdx-grid | 1000000 | compressed text | 14.23 (13.95 to 14.38) s | 0.65 (0.65 to 0.66) | 0.00 (0.00 to 0.00) s |
| mdx-grid | 1000000 | binary | 9.41 (9.36 to 9.46) s | 0.43 (0.43 to 0.43) | 0.00 (0.00 to 0.00) s |
| mdx-grid | 1000000 | compressed binary | 8.64 (8.63 to 8.68) s | 0.40 (0.40 to 0.40) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 1000000 | text | 18.71 (18.54 to 18.86) s |  | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 1000000 | compressed text | 13.56 (13.37 to 13.74) s | 0.72 (0.72 to 0.73) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 1000000 | binary | 10.80 (10.67 to 11.03) s | 0.58 (0.57 to 0.59) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 1000000 | compressed binary | 10.41 (10.26 to 10.81) s | 0.56 (0.54 to 0.58) | 0.00 (0.00 to 0.00) s |
| dax-fact | 400000 | text | 4.28 (4.21 to 4.31) s |  | 0.00 (0.00 to 0.00) s |
| dax-fact | 400000 | compressed text | 2.88 (2.84 to 2.89) s | 0.67 (0.66 to 0.68) | 0.00 (0.00 to 0.00) s |
| dax-fact | 400000 | binary | 1.43 (1.37 to 1.49) s | 0.33 (0.32 to 0.35) | 0.00 (0.00 to 0.00) s |
| dax-fact | 400000 | compressed binary | 1.25 (1.21 to 1.27) s | 0.29 (0.29 to 0.30) | 0.00 (0.00 to 0.00) s |
