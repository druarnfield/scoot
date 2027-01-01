## The two full-size runs

Both full-size runs have their results files: [53130145090](https://github.com/druarnfield/scoot/actions/runs/53130145090) and [53131517475](https://github.com/druarnfield/scoot/actions/runs/53131517475). Five counted rounds for MDX and three for DAX after one read not counted, the six arms moving on by one, a process a read, rows dropped. This replaces the two timing tables of the answer above, which were one round and a live log. Nothing here changes a direction given there; it corrects three things the observer found, listed at the end.

Processors (4 cores each): run 53130145090 Tabular on an AMD EPYC 9V74 and Multidimensional on an EPYC 7763; run 53131517475 Tabular on an EPYC 7763 and Multidimensional on an Intel Xeon Platinum 8573C. So each mode has two runs on two processors.

### Time, and the ratio over the driver on .NET 8 by round: middle (least to most)

| statement | run | driver, .NET 8 | driver, .NET Framework | scoot 0.3.2, text | scoot, compressed text | scoot, binary | scoot, compressed binary |
|---|---|---|---|---|---|---|---|
| Tabular MDX, dense grid | 53130145090 | 11.30 s | 14.71 s, 1.31 (1.19 to 1.37) | 16.03 s, 1.42 (1.29 to 1.47) | 10.43 s, 0.93 (0.86 to 0.95) | 7.57 s, 0.68 (0.62 to 0.69) | 7.06 s, 0.64 (0.57 to 0.65) |
| Tabular MDX, dense grid | 53131517475 | 13.99 s | 20.85 s, 1.48 (1.47 to 1.52) | 23.94 s, 1.73 (1.70 to 1.74) | 13.95 s, 1.01 (0.98 to 1.03) | 9.64 s, 0.69 (0.67 to 0.71) | 8.88 s, 0.64 (0.61 to 0.65) |
| Tabular MDX, mostly empty | 53130145090 | 10.46 s | 11.93 s, 1.15 (1.10 to 1.16) | 13.69 s, 1.31 (1.29 to 1.33) | 10.16 s, 0.97 (0.95 to 0.99) | 8.51 s, 0.81 (0.79 to 0.83) | 8.22 s, 0.78 (0.78 to 0.80) |
| Tabular MDX, mostly empty | 53131517475 | 13.17 s | 16.56 s, 1.26 (1.24 to 1.28) | 19.76 s, 1.49 (1.48 to 1.50) | 13.43 s, 1.01 (1.00 to 1.02) | 10.95 s, 0.83 (0.82 to 0.83) | 10.42 s, 0.78 (0.78 to 0.80) |
| Larger cube, dense | 53130145090 | 21.18 s | 38.29 s, 1.79 (1.74 to 1.84) | 22.45 s, 1.06 (1.03 to 1.08) | 14.53 s, 0.68 (0.67 to 0.69) | 8.75 s, 0.41 (0.40 to 0.42) | 8.40 s, 0.39 (0.39 to 0.40) |
| Larger cube, dense | 53131517475 | 20.02 s | 31.62 s, 1.59 (1.57 to 1.61) | 20.45 s, 1.03 (1.00 to 1.04) | 13.19 s, 0.66 (0.65 to 0.67) | 8.32 s, 0.42 (0.41 to 0.42) | 8.09 s, 0.40 (0.40 to 0.41) |
| Larger cube, mostly empty | 53130145090 | 15.71 s | 28.52 s, 1.78 (1.74 to 1.86) | 19.54 s, 1.24 (1.18 to 1.27) | 10.60 s, 0.67 (0.66 to 0.70) | 7.31 s, 0.46 (0.45 to 0.48) | 7.00 s, 0.44 (0.43 to 0.46) |
| Larger cube, mostly empty | 53131517475 | 14.75 s | 23.61 s, 1.59 (1.56 to 1.65) | 17.52 s, 1.18 (1.17 to 1.23) | 9.73 s, 0.66 (0.65 to 0.68) | 6.82 s, 0.46 (0.44 to 0.49) | 6.50 s, 0.44 (0.43 to 0.45) |
| Sample cube, sales | 53130145090 | 3.78 s | 3.43 s, 0.90 (0.89 to 0.93) | 2.69 s, 0.71 (0.70 to 0.73) | 2.22 s, 0.59 (0.57 to 0.60) | 1.83 s, 0.48 (0.48 to 0.49) | 1.78 s, 0.47 (0.46 to 0.48) |
| Sample cube, sales | 53131517475 | 3.76 s | 3.32 s, 0.88 (0.85 to 0.92) | 2.76 s, 0.74 (0.71 to 0.74) | 2.40 s, 0.64 (0.62 to 0.64) | 1.98 s, 0.53 (0.52 to 0.54) | 1.95 s, 0.52 (0.51 to 0.53) |
| Sample cube, mostly empty | 53130145090 | 11.88 s | 12.44 s, 1.05 (1.03 to 1.12) | 13.04 s, 1.10 (1.09 to 1.10) | 11.50 s, 0.97 (0.94 to 0.98) | 10.99 s, 0.92 (0.92 to 0.93) | 10.81 s, 0.91 (0.89 to 0.92) |
| Sample cube, mostly empty | 53131517475 | 12.35 s | 12.61 s, 1.02 (1.01 to 1.06) | 13.11 s, 1.06 (1.05 to 1.08) | 11.96 s, 0.96 (0.96 to 0.97) | 11.41 s, 0.92 (0.92 to 0.94) | 11.27 s, 0.91 (0.90 to 0.92) |
| Tabular DAX, fact table | 53130145090 | 53.54 s | 105.80 s, 1.98 (1.88 to 1.99) | 38.64 s, 0.73 (0.68 to 0.74) | 27.21 s, 0.51 (0.48 to 0.51) | 12.13 s, 0.23 (0.22 to 0.23) | 9.06 s, 0.17 (0.16 to 0.17) |
| Tabular DAX, fact table | 53131517475 | 71.31 s | 154.30 s, 2.16 (2.10 to 2.17) | 57.69 s, 0.81 (0.79 to 0.82) | 38.41 s, 0.54 (0.51 to 0.54) | 16.22 s, 0.23 (0.22 to 0.23) | 11.50 s, 0.16 (0.15 to 0.16) |
| Tabular DAX, wide table | 53130145090 | 69.18 s | 126.72 s, 1.83 (1.77 to 1.97) | 54.08 s, 0.78 (0.76 to 0.84) | 39.83 s, 0.58 (0.55 to 0.62) | 19.70 s, 0.28 (0.26 to 0.31) | 17.00 s, 0.25 (0.24 to 0.26) |
| Tabular DAX, wide table | 53131517475 | 87.66 s | 182.15 s, 2.08 (2.03 to 2.11) | 73.68 s, 0.84 (0.84 to 0.85) | 50.28 s, 0.57 (0.57 to 0.58) | 25.32 s, 0.29 (0.27 to 0.30) | 19.55 s, 0.22 (0.21 to 0.23) |
| Multidimensional DAX, customers | 53130145090 | 2.13 s | 2.39 s, 1.12 (1.07 to 1.16) | 1.43 s, 0.67 (0.66 to 0.68) | 0.81 s, 0.38 (0.38 to 0.39) | 0.40 s, 0.19 (0.18 to 0.20) | 0.30 s, 0.14 (0.14 to 0.14) |
| Multidimensional DAX, customers | 53131517475 | 1.94 s | 2.00 s, 1.02 (1.02 to 1.04) | 1.27 s, 0.66 (0.63 to 0.66) | 0.79 s, 0.41 (0.40 to 0.43) | 0.39 s, 0.20 (0.20 to 0.20) | 0.34 s, 0.17 (0.17 to 0.17) |

### The server's CPU over a read, middle of the rounds

| statement | run | driver, .NET 8 | driver, .NET Framework | scoot 0.3.2, text | scoot, compressed text | scoot, binary | scoot, compressed binary |
|---|---|---|---|---|---|---|---|
| Tabular MDX, dense grid | 53130145090 | 10.6 s | 11.0 s | 16.4 s | 11.5 s | 8.0 s | 7.3 s |
| Tabular MDX, dense grid | 53131517475 | 13.4 s | 14.2 s | 26.4 s | 15.0 s | 10.2 s | 9.5 s |
| Tabular MDX, mostly empty | 53130145090 | 10.3 s | 10.7 s | 13.8 s | 11.3 s | 8.8 s | 8.4 s |
| Tabular MDX, mostly empty | 53131517475 | 13.0 s | 13.7 s | 21.0 s | 14.3 s | 11.8 s | 10.7 s |
| Larger cube, dense | 53130145090 | 20.4 s | 19.8 s | 32.6 s | 23.2 s | 11.5 s | 10.3 s |
| Larger cube, dense | 53131517475 | 18.8 s | 18.4 s | 28.8 s | 21.6 s | 10.7 s | 9.9 s |
| Larger cube, mostly empty | 53130145090 | 17.3 s | 17.8 s | 31.2 s | 19.2 s | 9.6 s | 8.5 s |
| Larger cube, mostly empty | 53131517475 | 16.5 s | 16.2 s | 28.6 s | 17.8 s | 9.0 s | 8.1 s |
| Sample cube, sales | 53130145090 | 2.2 s | 2.2 s | 2.7 s | 2.2 s | 1.8 s | 1.8 s |
| Sample cube, sales | 53131517475 | 2.4 s | 2.3 s | 2.8 s | 2.4 s | 2.0 s | 2.0 s |
| Sample cube, mostly empty | 53130145090 | 14.0 s | 14.2 s | 18.9 s | 14.1 s | 11.9 s | 11.4 s |
| Sample cube, mostly empty | 53131517475 | 14.4 s | 14.5 s | 18.0 s | 14.3 s | 12.2 s | 11.8 s |
| Tabular DAX, fact table | 53130145090 | 28.6 s | 28.8 s | 40.0 s | 27.4 s | 12.3 s | 9.1 s |
| Tabular DAX, fact table | 53131517475 | 37.3 s | 36.6 s | 61.8 s | 39.7 s | 17.5 s | 12.0 s |
| Tabular DAX, wide table | 53130145090 | 42.2 s | 42.5 s | 55.4 s | 40.4 s | 19.9 s | 18.1 s |
| Tabular DAX, wide table | 53131517475 | 52.1 s | 52.6 s | 78.4 s | 52.0 s | 25.8 s | 20.8 s |
| Multidimensional DAX, customers | 53130145090 | 0.8 s | 0.8 s | 1.5 s | 0.9 s | 0.4 s | 0.3 s |
| Multidimensional DAX, customers | 53131517475 | 0.7 s | 0.8 s | 1.3 s | 0.8 s | 0.4 s | 0.3 s |

What the two runs say together:

- **Scoot 0.3.2 against the driver on .NET 8.** Behind on Tabular MDX in both runs (1.31 to 1.73). On the larger cube level on the dense statement (1.03, 1.06) and behind on the mostly empty one (1.18 to 1.24). Ahead on the sample cube's sales statement and on every DAX statement.
- **Scoot asking for compression.** Level with the driver on Tabular MDX: 0.93 and 1.01 on the dense grid, 0.97 and 1.01 on the mostly empty one. The first run's rounds reach down to 0.86; the second's stay within 0.98 to 1.03. Ahead on the larger cube (0.66 to 0.68), on the sample cube's sales (0.59, 0.64), and on DAX (0.38 to 0.58). Level on the sample cube's mostly empty statement (0.96, 0.97).
- **The binary reader, compressed.** 0.64 on the dense Tabular grid in both runs, 0.78 on the mostly empty one in both, 0.39 to 0.44 on the larger cube, 0.47 and 0.52 on the sample cube's sales, 0.91 on its mostly empty statement, and 0.14 to 0.25 on DAX.
- **The ratios carry between processors where the seconds do not**, except scoot 0.3.2 on the dense Tabular grid, which is 1.42 on one processor and 1.73 on another: the text arm moves with the processor more than the others do.
- **The server's CPU** is least for the binary arms on every statement in both runs, and the driver costs the server a little less than scoot's compressed-text arm for the same bytes in both (not run down, as the answer says).

### Beside the rounds

- **Printing an undeclared cell** (run 53131517475, compressed binary, three reads each after one not counted, turn about). The read's time does not move: 8.82 s against 8.84 s on the dense Tabular grid, 10.44 against 10.46 on the mostly empty one, 8.02 against 8.05 and 6.47 against 6.51 on the larger cube. The reader's own CPU rises a little on the larger cube (1.88 to 2.03 s, 1.41 to 1.67 s). The text printed is Go's spelling, not the server's; #578 takes the server's spelling up.
- **The driver's properties tried on scoot** (both runs, four MDX statements a mode, compressed text and compressed binary). `Content` and the three identifiers change neither the time, nor the server's CPU, nor the bytes received, which are the same to the byte with and without. `LocaleIdentifier` added to a statement is refused: "The 'LocaleIdentifier' property is not overwritable and cannot be assigned a new value" (code `0xC10C0047`; seen in the owner's paste of the live log; the results file records only that those reads failed).
- **`Protocol Format=Binary`** alone, and with `Transport Compression=Compressed`, on .NET 8 (run 53130145090, both modes, both protection levels): the OPTIONS byte is still `0x10` and `0x11`, and the replies `application/xml+xpress`. With the settings of the trial that is every setting tried, and none made the driver ask for binary XML. So: the driver never asked for binary XML. That it cannot read it is not shown.
- **scoot through the same relay** (run 53130145090): its replies come in records of at most 7,288 bytes of data, as the driver's do. Asking for binary once the session has begun, scoot's `EndSession` is answered in compressed binary too, which its close does not read; a built reader must ask for text on that message or read the reply.

### Corrections to the answer above, from the observer's reply

- **The two mostly empty Multidimensional statements** are in the tables here. The sample cube's is the weakest row for every arm: 0.91 for compressed binary, 0.96 to 0.97 for compressed text.
- **"Level on the larger cube"** for scoot 0.3.2 holds for the dense statement only; on the mostly empty one it is behind (1.18 to 1.24).
- **"Doubles bit for bit"** does not hold for NaN: scoot's text reading gives bits `7ff8000000000001`, the binary reading and the driver `fff8000000000000`. The comparison tool counted every NaN as equal.
- **The cancel's fault** was "The operation was cancelled by the user" in one of three Multidimensional captures of the trial and "Internal error: The operation terminated unsuccessfully" in the other two.
- **"The driver's time is its own CPU"** is shown on DAX. On MDX the read is bound by the server.

The runs' tables, value comparisons, protection notes and wire indexes are on the branch under `docs/research/ssas-adomd/runs/`; the message-by-message wire reports of these two runs are in each run's `reports` artifact and not on the branch. The raw results, cells and dumps are the runs' artifacts.
