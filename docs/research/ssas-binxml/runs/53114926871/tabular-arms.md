## tabular: the read end to end, the client alone, 5 rounds after one not counted

| statement | rows | arm | time, middle (least to most) | over text, middle of the rounds (least to most) | server's CPU, middle (least to most) |
|---|---|---|---|---|---|
| dax-wide | 150000 | text | 1.64 (1.63 to 1.66) s |  | 0.00 (0.00 to 0.00) s |
| dax-wide | 150000 | compressed text | 1.40 (1.39 to 1.42) s | 0.86 (0.85 to 0.87) | 0.00 (0.00 to 0.00) s |
| dax-wide | 150000 | binary | 0.79 (0.77 to 0.80) s | 0.48 (0.47 to 0.49) | 0.00 (0.00 to 0.00) s |
| dax-wide | 150000 | compressed binary | 0.76 (0.75 to 0.77) s | 0.46 (0.46 to 0.47) | 0.00 (0.00 to 0.00) s |
| mdx-grid | 1000000 | text | 24.17 (24.09 to 24.31) s |  | 0.00 (0.00 to 0.00) s |
| mdx-grid | 1000000 | compressed text | 14.61 (14.49 to 14.68) s | 0.60 (0.60 to 0.61) | 0.00 (0.00 to 0.00) s |
| mdx-grid | 1000000 | binary | 10.00 (9.94 to 10.09) s | 0.42 (0.41 to 0.42) | 0.00 (0.00 to 0.00) s |
| mdx-grid | 1000000 | compressed binary | 9.37 (9.24 to 9.47) s | 0.39 (0.38 to 0.39) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 1000000 | text | 20.30 (20.16 to 20.40) s |  | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 1000000 | compressed text | 14.32 (14.19 to 14.50) s | 0.71 (0.70 to 0.72) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 1000000 | binary | 11.65 (11.60 to 11.67) s | 0.57 (0.57 to 0.58) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 1000000 | compressed binary | 11.21 (11.13 to 11.63) s | 0.55 (0.55 to 0.58) | 0.00 (0.00 to 0.00) s |
| dax-fact | 400000 | text | 4.74 (4.58 to 4.94) s |  | 0.00 (0.00 to 0.00) s |
| dax-fact | 400000 | compressed text | 3.31 (3.26 to 3.32) s | 0.70 (0.67 to 0.72) | 0.00 (0.00 to 0.00) s |
| dax-fact | 400000 | binary | 1.48 (1.46 to 1.57) s | 0.31 (0.30 to 0.33) | 0.00 (0.00 to 0.00) s |
| dax-fact | 400000 | compressed binary | 1.26 (1.23 to 1.32) s | 0.27 (0.25 to 0.28) | 0.00 (0.00 to 0.00) s |
