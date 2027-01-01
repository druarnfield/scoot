## multidimensional: the read end to end, the client alone, 5 rounds after one not counted

| statement | rows | arm | time, middle (least to most) | over text, middle of the rounds (least to most) | server's CPU, middle (least to most) |
|---|---|---|---|---|---|
| mdx-sparse | 683908 | text | 9.91 (9.70 to 10.35) s |  | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 683908 | compressed text | 8.91 (8.83 to 8.96) s | 0.90 (0.85 to 0.92) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 683908 | binary | 8.54 (8.45 to 8.61) s | 0.86 (0.83 to 0.89) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 683908 | compressed binary | 8.47 (8.36 to 8.50) s | 0.85 (0.81 to 0.87) | 0.00 (0.00 to 0.00) s |
| benchmd-dense | 2000000 | text | 16.06 (15.98 to 16.12) s |  | 0.00 (0.00 to 0.00) s |
| benchmd-dense | 2000000 | compressed text | 11.43 (11.19 to 11.59) s | 0.71 (0.70 to 0.72) | 0.00 (0.00 to 0.00) s |
| benchmd-dense | 2000000 | binary | 6.98 (6.97 to 7.08) s | 0.44 (0.43 to 0.44) | 0.00 (0.00 to 0.00) s |
| benchmd-dense | 2000000 | compressed binary | 6.79 (6.77 to 6.88) s | 0.42 (0.42 to 0.43) | 0.00 (0.00 to 0.00) s |
| benchmd-sparse | 2000000 | text | 13.09 (13.02 to 13.25) s |  | 0.00 (0.00 to 0.00) s |
| benchmd-sparse | 2000000 | compressed text | 7.96 (7.88 to 8.12) s | 0.61 (0.60 to 0.62) | 0.00 (0.00 to 0.00) s |
| benchmd-sparse | 2000000 | binary | 6.02 (5.88 to 6.58) s | 0.46 (0.45 to 0.51) | 0.00 (0.00 to 0.00) s |
| benchmd-sparse | 2000000 | compressed binary | 5.78 (5.70 to 5.84) s | 0.44 (0.44 to 0.44) | 0.00 (0.00 to 0.00) s |
