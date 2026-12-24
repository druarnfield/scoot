# Measured: whole pipeline runs through the engine (#260)

24 December 2026. 16 virtual CPUs (AMD EPYC), 62 GB, shared with other work: the last column is the machine's load average after the run, and **each row is one reading**. Source and target are tables in the same SQL Server 2019 container (`compose.yaml`, 3 GB memory limit). 10 columns, about 100 bytes a row; 1,000,000 rows, or 3,000,000 for 1,000,000 groups. Differences under about a third mean nothing.

Seconds. `check+load+apply` is everything after the extract, which is the same with fingerprints or without. `target held` is from the first change to the target until the commit. `load` includes loading the new fingerprints. Rows where the group count is 1 are strategy `full`.

| groups | target | run | rows written | extract | hash | read recorded | compare | load | load new fingerprints | record them | target held | check+load+apply | machine load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 10000 | heap | first run | 1000000 | 2.4 | 1.00 | 0.00 | 0.02 | 1.82 | 0.08 | 0.13 | 1.30 | **4.3** | 10.18 |
| 10000 | heap | nothing changed | 0 | 2.0 | 1.02 | 0.16 | 0.04 | 0.01 | 0.01 | 0.07 | 0.00 | **1.4** | 10.17 |
| 10000 | heap | 1% changed | 10000 | 2.5 | 1.28 | 0.09 | 0.06 | 0.34 | 0.15 | 0.07 | 0.42 | **2.3** | 10.31 |
| 10000 | heap | 10% changed | 100000 | 4.0 | 1.44 | 0.20 | 0.02 | 0.97 | 0.05 | 0.10 | 9.04 | **11.8** | 12.82 |
| 10000 | heap | 50% changed | 500000 | 2.3 | 0.68 | 0.14 | 0.02 | 1.90 | 0.05 | 0.28 | 11.11 | **14.2** | 17.90 |
| 10000 | heap | 100% changed | 1000000 | 1.5 | 1.10 | 0.06 | 0.02 | 1.62 | 0.07 | 0.52 | 21.24 | **24.6** | 11.89 |
| 10000 | heap | new hash, nothing changed | 0 | 1.7 | 0.84 | 0.05 | 0.02 | 0.06 | 0.06 | 0.12 | 0.00 | **1.2** | 11.89 |
| 10000 | heap | no fingerprints | 1000000 | 1.5 | 0.00 | 0.00 | 0.00 | 1.56 | 0.00 | 0.00 | 16.34 | **17.9** | 10.79 |
| 100 | heap | first run | 1000000 | 3.6 | 1.47 | 0.00 | 0.03 | 3.17 | 0.10 | 0.06 | 1.36 | **6.1** | 5.52 |
| 100 | heap | nothing changed | 0 | 2.8 | 0.93 | 0.15 | 0.01 | 0.01 | 0.01 | 0.02 | 0.00 | **1.2** | 6.28 |
| 100 | heap | 1% changed | 10000 | 2.1 | 0.46 | 0.04 | 0.01 | 0.15 | 0.04 | 0.03 | 0.56 | **1.1** | 6.42 |
| 100 | heap | 10% changed | 100000 | 1.7 | 0.62 | 0.03 | 0.01 | 0.81 | 0.07 | 0.04 | 4.55 | **6.1** | 6.10 |
| 100 | heap | 50% changed | 500000 | 2.6 | 1.09 | 0.03 | 0.01 | 1.20 | 0.05 | 0.06 | 21.88 | **24.3** | 6.24 |
| 100 | heap | 100% changed | 1000000 | 2.6 | 0.49 | 0.13 | 0.04 | 5.67 | 0.07 | 0.03 | 35.25 | **41.6** | 7.36 |
| 100 | heap | new hash, nothing changed | 0 | 1.9 | 0.72 | 0.03 | 0.02 | 0.04 | 0.04 | 0.03 | 0.00 | **0.9** | 7.01 |
| 100 | heap | no fingerprints | 1000000 | 1.4 | 0.00 | 0.00 | 0.00 | 1.65 | 0.00 | 0.00 | 19.44 | **21.1** | 7.47 |
| 1000000 | heap | first run | 3000000 | 4.6 | 3.12 | 0.00 | 0.07 | 5.87 | 0.95 | 8.45 | 2.04 | **19.6** | 6.93 |
| 1000000 | heap | nothing changed | 0 | 5.4 | 1.35 | 0.90 | 0.30 | 0.01 | 0.01 | 0.02 | 0.00 | **2.7** | 6.62 |
| 1000000 | heap | 1% changed | 30000 | 5.0 | 4.12 | 1.08 | 0.55 | 0.26 | 0.07 | 0.77 | 1.33 | **8.2** | 6.51 |
| 1000000 | heap | 10% changed | 300000 | 5.9 | 2.39 | 0.75 | 0.42 | 0.88 | 0.27 | 2.79 | 7.37 | **14.7** | 6.54 |
| 1000000 | heap | 50% changed | 1500000 | 5.1 | 3.39 | 1.42 | 0.38 | 3.32 | 0.97 | 17.81 | 41.68 | **68.2** | 7.02 |
| 1000000 | heap | new hash, nothing changed | 0 | 6.2 | 7.74 | 3.05 | 0.51 | 1.44 | 1.44 | 19.81 | 0.00 | **32.7** | 8.26 |
| 1000000 | heap | no fingerprints | 3000000 | 5.1 | 0.00 | 0.00 | 0.00 | 5.20 | 0.00 | 0.00 | 86.28 | **84.6** | 7.52 |
| 10000 | clustered | first run | 1000000 | 1.4 | 0.60 | 0.00 | 0.01 | 11.14 | 0.07 | 0.08 | 0.86 | **12.7** | 6.28 |
| 10000 | clustered | nothing changed | 0 | 1.5 | 0.62 | 0.07 | 0.02 | 0.01 | 0.01 | 0.03 | 0.00 | **0.8** | 6.02 |
| 10000 | clustered | 1% changed | 10000 | 2.2 | 0.63 | 0.04 | 0.03 | 0.15 | 0.04 | 0.05 | 0.19 | **1.1** | 6.02 |
| 10000 | clustered | 10% changed | 100000 | 1.5 | 0.56 | 0.04 | 0.06 | 0.69 | 0.04 | 0.07 | 2.63 | **4.1** | 5.87 |
| 10000 | clustered | 50% changed | 500000 | 2.2 | 0.93 | 0.06 | 0.03 | 1.34 | 0.10 | 0.23 | 14.09 | **16.7** | 6.81 |
| 10000 | clustered | 100% changed | 1000000 | 1.7 | 0.76 | 0.08 | 0.03 | 1.20 | 0.06 | 0.49 | 20.17 | **22.8** | 4.98 |
| 10000 | clustered | new hash, nothing changed | 0 | 1.8 | 6.35 | 0.17 | 0.28 | 0.69 | 0.69 | 0.42 | 0.00 | **8.0** | 5.08 |
| 10000 | clustered | no fingerprints | 1000000 | 2.3 | 0.00 | 0.00 | 0.00 | 2.49 | 0.00 | 0.00 | 26.71 | **29.1** | 4.73 |
| 1000000 | clustered | first run | 3000000 | 7.3 | 4.74 | 0.00 | 0.09 | 62.34 | 1.73 | 10.09 | 1.50 | **79.1** | 6.81 |
| 1000000 | clustered | nothing changed | 0 | 8.9 | 7.42 | 1.45 | 0.55 | 0.03 | 0.03 | 0.05 | 0.00 | **9.6** | 7.81 |
| 1000000 | clustered | 1% changed | 30000 | 9.5 | 8.59 | 1.22 | 0.60 | 0.39 | 0.09 | 2.33 | 1.69 | **14.9** | 11.82 |
| 1000000 | clustered | 10% changed | 300000 | 5.8 | 2.52 | 0.76 | 0.49 | 1.15 | 0.29 | 4.00 | 7.82 | **16.8** | 11.92 |
| 1000000 | clustered | new hash, nothing changed | 0 | 5.1 | 2.78 | 1.32 | 0.56 | 1.15 | 1.15 | 25.02 | 0.00 | **31.0** | 8.22 |
| 1000000 | clustered | no fingerprints | 3000000 | 5.2 | 0.00 | 0.00 | 0.00 | 3.92 | 0.00 | 0.00 | 92.01 | **89.3** | 6.17 |
| 1 | heap | first run | 1000000 | 3.2 | 2.31 | 0.00 | 0.01 | 2.54 | 0.00 | 0.00 | 0.44 | **5.5** | 6.43 |
| 1 | heap | nothing changed | 0 | 1.9 | 0.60 | 0.00 | 0.01 | 0.00 | 0.00 | 0.00 | 0.00 | **0.7** | 6.43 |
| 1 | heap | changed (full) | 1000000 | 1.7 | 0.51 | 0.00 | 0.01 | 1.42 | 0.00 | 0.00 | 0.08 | **2.0** | 12.04 |
| 1 | heap | no fingerprints (full) | 1000000 | 1.7 | 0.00 | 0.00 | 0.00 | 2.37 | 0.00 | 0.00 | 0.08 | **2.5** | 12.68 |
| 1 | clustered | first run | 1000000 | 1.6 | 0.44 | 0.00 | 0.01 | 9.39 | 0.00 | 0.00 | 0.43 | **10.3** | 9.41 |
| 1 | clustered | nothing changed | 0 | 1.6 | 0.76 | 0.02 | 0.04 | 0.00 | 0.00 | 0.01 | 0.00 | **0.9** | 9.41 |
| 1 | clustered | changed (full) | 1000000 | 1.9 | 0.83 | 0.01 | 0.01 | 12.87 | 0.00 | 0.00 | 0.06 | **14.0** | 9.06 |
| 1 | clustered | no fingerprints (full) | 1000000 | 1.4 | 0.00 | 0.00 | 0.00 | 9.94 | 0.00 | 0.00 | 0.05 | **10.0** | 7.57 |
