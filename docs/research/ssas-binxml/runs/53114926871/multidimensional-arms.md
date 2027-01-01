## multidimensional: the read end to end, the client alone, 5 rounds after one not counted

| statement | rows | arm | time, middle (least to most) | over text, middle of the rounds (least to most) | server's CPU, middle (least to most) |
|---|---|---|---|---|---|
| mdx-sparse | 683908 | text | 7.39 (7.19 to 7.57) s |  | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 683908 | compressed text | 6.81 (6.68 to 6.85) s | 0.93 (0.90 to 0.93) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 683908 | binary | 6.60 (6.37 to 6.77) s | 0.89 (0.86 to 0.92) | 0.00 (0.00 to 0.00) s |
| mdx-sparse | 683908 | compressed binary | 6.43 (6.29 to 6.57) s | 0.87 (0.85 to 0.90) | 0.00 (0.00 to 0.00) s |
| benchmd-dense | 2000000 | text | 12.14 (11.88 to 12.21) s |  | 0.00 (0.00 to 0.00) s |
| benchmd-dense | 2000000 | compressed text | 8.08 (7.93 to 8.32) s | 0.66 (0.66 to 0.70) | 0.00 (0.00 to 0.00) s |
| benchmd-dense | 2000000 | binary | 5.20 (5.04 to 5.24) s | 0.43 (0.42 to 0.44) | 0.00 (0.00 to 0.00) s |
| benchmd-dense | 2000000 | compressed binary | 5.05 (4.94 to 5.13) s | 0.42 (0.41 to 0.42) | 0.00 (0.00 to 0.00) s |
| benchmd-sparse | 2000000 | text | 9.66 (9.57 to 9.82) s |  | 0.00 (0.00 to 0.00) s |
| benchmd-sparse | 2000000 | compressed text | 5.86 (5.67 to 6.01) s | 0.61 (0.58 to 0.63) | 0.00 (0.00 to 0.00) s |
| benchmd-sparse | 2000000 | binary | 4.32 (4.29 to 4.43) s | 0.45 (0.44 to 0.46) | 0.00 (0.00 to 0.00) s |
| benchmd-sparse | 2000000 | compressed binary | 4.25 (4.21 to 4.32) s | 0.44 (0.43 to 0.45) | 0.00 (0.00 to 0.00) s |
