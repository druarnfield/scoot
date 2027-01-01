The server's CPU is read: msmdsrv has used 68.97 s so far.

## multidimensional: the read end to end, the client alone, 5 rounds after one not counted

| statement | rows | arm | time, middle (least to most) | over text, middle of the rounds (least to most) | server's CPU, middle (least to most) |
|---|---|---|---|---|---|
| mdx-sparse | 683908 | text | 12.99 (12.80 to 13.07) s |  | 17.95 (17.55 to 18.06) s |
| mdx-sparse | 683908 | compressed text | 12.06 (11.93 to 12.20) s | 0.93 (0.92 to 0.94) | 14.52 (14.30 to 14.72) s |
| mdx-sparse | 683908 | binary | 11.41 (11.28 to 11.48) s | 0.88 (0.87 to 0.89) | 12.20 (12.03 to 12.30) s |
| mdx-sparse | 683908 | compressed binary | 11.26 (11.00 to 11.38) s | 0.86 (0.86 to 0.88) | 11.77 (11.48 to 11.98) s |
| benchmd-dense | 2000000 | text | 19.56 (19.49 to 19.72) s |  | 28.62 (28.25 to 28.81) s |
| benchmd-dense | 2000000 | compressed text | 13.45 (13.07 to 13.51) s | 0.68 (0.67 to 0.69) | 21.30 (20.72 to 21.95) s |
| benchmd-dense | 2000000 | binary | 8.10 (7.88 to 8.17) s | 0.41 (0.40 to 0.42) | 10.50 (10.11 to 10.56) s |
| benchmd-dense | 2000000 | compressed binary | 7.80 (7.72 to 7.96) s | 0.40 (0.39 to 0.41) | 9.64 (9.39 to 9.95) s |
| benchmd-sparse | 2000000 | text | 17.02 (16.84 to 17.52) s |  | 27.81 (27.56 to 28.08) s |
| benchmd-sparse | 2000000 | compressed text | 9.80 (9.53 to 9.93) s | 0.57 (0.57 to 0.58) | 18.69 (18.09 to 18.97) s |
| benchmd-sparse | 2000000 | binary | 6.50 (6.40 to 6.65) s | 0.38 (0.38 to 0.39) | 8.58 (8.44 to 8.67) s |
| benchmd-sparse | 2000000 | compressed binary | 6.35 (6.30 to 6.54) s | 0.37 (0.37 to 0.38) | 8.05 (7.81 to 8.39) s |
