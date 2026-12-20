# Encoder runs: full tables

## This machine (16 vCPU shared VM), compose SQL Server 2019

### fact into heap

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 5 | 22.1 (18.0-38.0) | 226,324 |  | 2.5 | 0.1 | 377 | 385 | 5 | 1 / 1.0 | 6.6-11.7 |
| 1 | encoder, stream read | 5 | 19.7 (18.6-21.5) | 254,078 | 0.89 | 5.0 | 0.2 | 362 | 578 | 4 | 1 / 1.0 | 5.5-8.5 |
| 1 | encoder, stream read, packet 16383 | 5 | 18.2 (16.7-21.2) | 275,073 | 0.82 | 4.5 | 0.3 | 362 | 543 | 4 | 1 / 1.0 | 6.3-9.7 |
| 1 | go bulk, raw read, packet 16383 | 5 | 42.7 (31.8-43.6) | 117,018 | 1.93 | 57.3 | 1.3 | 362 | 652 | 4 | 1 / 0.7 | 5.5-8.7 |
| 4 | extension | 5 | 7.3 (6.1-12.3) | 682,749 |  | 2.3 | 0.3 | 377 | 388 | 5 | 4 / 3.3 | 6.0-9.8 |
| 4 | encoder, stream read | 5 | 6.0 (5.9-7.7) | 839,412 | 0.81 | 7.2 | 1.2 | 362 | 563 | 4 | 4 / 3.7 | 5.5-10.0 |
| 4 | encoder, stream read, packet 16383 | 5 | 6.1 (5.0-6.4) | 824,941 | 0.83 | 4.9 | 1.0 | 362 | 546 | 4 | 4 / 3.5 | 5.5-9.7 |
| 4 | go bulk, raw read, packet 16383 | 5 | 19.0 (16.3-24.9) | 263,017 | 2.60 | 68.3 | 3.6 | 362 | 678 | 4 | 4 / 2.0 | 5.9-10.2 |
| 8 | extension | 5 | 3.9 (3.2-4.8) | 1,291,843 |  | 2.1 | 0.5 | 377 | 393 | 5 | 8 / 6.5 | 6.1-16.5 |
| 8 | encoder, stream read | 5 | 4.0 (3.2-9.0) | 1,246,679 | 1.04 | 4.6 | 1.2 | 362 | 584 | 4 | 8 / 6.4 | 5.2-13.7 |
| 8 | encoder, stream read, packet 16383 | 5 | 3.2 (2.5-6.2) | 1,569,329 | 0.82 | 4.1 | 1.4 | 362 | 575 | 4 | 8 / 7.4 | 5.9-15.4 |
| 8 | go bulk, raw read, packet 16383 | 5 | 16.3 (11.2-36.1) | 307,644 | 4.20 | 71.6 | 4.5 | 362 | 678 | 4 | 8 / 3.2 | 4.7-13.2 |

### text into heap

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 3 | 15.0 (13.6-18.7) | 133,253 |  | 9.0 | 0.5 | 602 | 617 | 6 | 1 / 1.0 | 9.1-15.2 |
| 1 | encoder, stream read, packet 16383 | 3 | 12.5 (10.5-14.0) | 159,396 | 0.84 | 11.1 | 0.9 | 588 | 677 | 6 | 1 / 1.0 | 8.8-13.6 |
| 4 | extension | 3 | 5.6 (4.7-13.7) | 357,600 |  | 9.0 | 1.6 | 603 | 626 | 6 | 4 / 3.4 | 8.7-13.1 |
| 4 | encoder, stream read, packet 16383 | 3 | 5.5 (3.6-14.9) | 365,974 | 0.98 | 21.4 | 3.9 | 588 | 720 | 6 | 4 / 3.4 | 8.6-15.3 |
| 8 | extension | 3 | 3.9 (3.3-7.5) | 517,557 |  | 9.5 | 2.5 | 603 | 642 | 6 | 8 / 6.9 | 8.2-14.1 |
| 8 | encoder, stream read, packet 16383 | 3 | 9.0 (6.5-9.4) | 223,359 | 2.32 | 38.8 | 4.1 | 588 | 763 | 6 | 8 / 4.4 | 10.6-14.0 |

### wide into heap

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 3 | 24.7 (23.6-28.1) | 81,105 |  | 6.8 | 0.3 | 789 | 811 | 12 | 1 / 1.0 | 6.9-16.1 |
| 1 | encoder, stream read | 3 | 33.7 (29.6-35.5) | 59,337 | 1.37 | 14.0 | 0.4 | 774 | 858 | 11 | 1 / 1.0 | 6.9-10.3 |
| 1 | encoder, stream read, packet 16383 | 3 | 22.9 (22.7-26.8) | 87,167 | 0.93 | 8.6 | 0.4 | 774 | 852 | 11 | 1 / 1.0 | 7.2-16.6 |
| 1 | go bulk, raw read, packet 16383 | 3 | 66.0 (50.7-86.4) | 30,294 | 2.68 | 97.4 | 1.6 | 775 | 1636 | 11 | 1 / 0.7 | 5.5-10.2 |
| 4 | extension | 3 | 11.9 (9.3-14.7) | 168,478 |  | 11.8 | 1.1 | 789 | 822 | 12 | 4 / 3.4 | 5.9-9.1 |
| 4 | encoder, stream read | 3 | 10.8 (9.8-11.2) | 185,750 | 0.91 | 13.1 | 1.2 | 774 | 909 | 11 | 4 / 3.5 | 5.7-8.6 |
| 4 | encoder, stream read, packet 16383 | 3 | 7.9 (7.0-11.6) | 253,150 | 0.67 | 9.3 | 1.3 | 775 | 898 | 11 | 4 / 3.6 | 5.4-8.9 |
| 4 | go bulk, raw read, packet 16383 | 3 | 45.4 (30.0-46.3) | 44,033 | 3.83 | 192.4 | 4.2 | 774 | 1667 | 11 | 4 / 2.0 | 5.7-14.4 |
| 8 | extension | 3 | 6.6 (6.3-9.4) | 303,271 |  | 11.7 | 1.6 | 789 | 839 | 12 | 8 / 6.7 | 7.1-11.7 |
| 8 | encoder, stream read | 3 | 16.3 (8.9-25.3) | 122,453 | 2.48 | 46.8 | 2.9 | 774 | 981 | 11 | 8 / 4.7 | 7.7-10.7 |
| 8 | encoder, stream read, packet 16383 | 3 | 10.8 (6.5-18.5) | 184,866 | 1.64 | 19.8 | 3.1 | 774 | 970 | 11 | 8 / 5.0 | 7.8-11.6 |
| 8 | go bulk, raw read, packet 16383 | 3 | 27.0 (25.9-34.6) | 74,077 | 4.09 | 127.2 | 4.9 | 774 | 1672 | 11 | 8 / 3.0 | 8.0-15.4 |

distinct checksums of what landed, fact at 5000000 rows: 1
distinct checksums of what landed, text at 2000000 rows: 1
distinct checksums of what landed, wide at 2000000 rows: 1
connections as the server saw them (variant, encrypted, packet size): [('encoder', 'TRUE', 4266), ('encoder', 'TRUE', 16362), ('extension', 'TRUE', 16362), ('go bulk', 'TRUE', 16362)]

## GitHub Actions ubuntu-24.04 runner (4 cores, 16 GiB), SQL Server 2019 CU32 in a container, run 50599690310

### fact into heap

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 3 | 5.3 (5.2-5.5) | 938,590 |  | 0.4 | 0.1 | 393 | 399 | 5 | 1 / 1.0 | 1.8-3.5 |
| 1 | encoder, stream read | 3 | 5.2 (5.2-5.4) | 955,416 | 0.98 | 0.9 | 0.2 | 353 | 424 | 5 | 1 / 1.0 | 1.6-3.3 |
| 1 | encoder, stream read, packet 16383 | 3 | 4.8 (4.7-5.0) | 1,040,207 | 0.90 | 0.8 | 0.2 | 353 | 416 | 5 | 1 / 1.0 | 1.7-3.5 |
| 1 | go bulk, raw read, packet 16383 | 3 | 8.8 (8.8-9.1) | 565,109 | 1.66 | 9.5 | 1.1 | 353 | 636 | 5 | 1 / 0.8 | 1.6-3.1 |
| 4 | extension | 3 | 2.9 (2.3-3.4) | 1,716,075 |  | 0.3 | 0.1 | 394 | 402 | 5 | 4 / 3.7 | 1.7-2.8 |
| 4 | encoder, stream read | 3 | 3.4 (3.3-3.4) | 1,488,066 | 1.15 | 1.0 | 0.3 | 353 | 449 | 4 | 4 / 3.1 | 1.6-2.5 |
| 4 | encoder, stream read, packet 16383 | 3 | 3.1 (3.0-3.3) | 1,620,517 | 1.06 | 0.9 | 0.3 | 353 | 448 | 6 | 4 / 3.1 | 1.7-2.6 |
| 4 | go bulk, raw read, packet 16383 | 3 | 6.7 (6.7-6.8) | 745,011 | 2.30 | 15.2 | 2.3 | 353 | 643 | 5 | 4 / 1.8 | 1.6-3.1 |
| 8 | extension | 3 | 2.8 (2.7-2.8) | 1,805,104 |  | 0.3 | 0.1 | 394 | 407 | 6 | 8 / 5.8 | 1.9-3.2 |
| 8 | encoder, stream read | 3 | 2.9 (2.8-3.0) | 1,716,367 | 1.05 | 1.0 | 0.3 | 353 | 496 | 6 | 8 / 6.4 | 1.9-3.5 |
| 8 | encoder, stream read, packet 16383 | 3 | 2.7 (2.3-3.0) | 1,881,251 | 0.96 | 0.9 | 0.4 | 353 | 500 | 4 | 8 / 6.5 | 1.9-3.3 |
| 8 | go bulk, raw read, packet 16383 | 3 | 6.8 (6.8-6.8) | 734,797 | 2.46 | 15.5 | 2.3 | 353 | 645 | 5 | 8 / 1.7 | 1.8-3.7 |

### text into heap

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 3 | 3.7 (3.7-3.8) | 537,158 |  | 1.7 | 0.5 | 619 | 627 | 10 | 1 / 1.0 | 2.9-5.0 |
| 1 | encoder, stream read, packet 16383 | 3 | 3.0 (2.9-3.0) | 677,335 | 0.79 | 2.2 | 0.7 | 578 | 609 | 6 | 1 / 1.0 | 2.9-4.8 |
| 4 | extension | 3 | 2.4 (2.4-2.5) | 823,609 |  | 2.0 | 0.8 | 618 | 638 | 6 | 4 / 3.4 | 3.0-4.3 |
| 4 | encoder, stream read, packet 16383 | 3 | 2.2 (2.2-2.2) | 907,705 | 0.91 | 2.8 | 1.3 | 578 | 664 | 6 | 4 / 3.3 | 3.3-4.3 |
| 8 | extension | 3 | 2.1 (2.0-2.1) | 960,041 |  | 2.2 | 1.1 | 619 | 650 | 6 | 8 / 7.2 | 3.6-4.4 |
| 8 | encoder, stream read, packet 16383 | 3 | 2.1 (1.9-2.1) | 968,927 | 0.99 | 2.9 | 1.4 | 578 | 718 | 6 | 8 / 6.6 | 3.8-5.0 |

### wide into heap

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 3 | 7.2 (7.2-7.3) | 277,357 |  | 1.3 | 0.2 | 805 | 817 | 12 | 1 / 1.0 | 2.9-4.1 |
| 1 | encoder, stream read | 3 | 8.5 (8.4-8.6) | 236,643 | 1.17 | 2.2 | 0.3 | 765 | 794 | 15 | 1 / 1.0 | 2.4-3.2 |
| 1 | encoder, stream read, packet 16383 | 3 | 7.2 (7.1-7.3) | 278,525 | 1.00 | 2.1 | 0.3 | 765 | 794 | 15 | 1 / 1.0 | 2.8-3.6 |
| 1 | go bulk, raw read, packet 16383 | 3 | 13.3 (13.1-13.3) | 150,833 | 1.84 | 15.0 | 1.1 | 765 | 1594 | 11 | 1 / 0.6 | 2.2-2.8 |
| 4 | extension | 3 | 4.2 (3.6-4.6) | 470,813 |  | 1.4 | 0.3 | 805 | 827 | 12 | 4 / 3.2 | 2.1-3.2 |
| 4 | encoder, stream read | 3 | 5.4 (4.1-5.4) | 371,890 | 1.27 | 2.5 | 0.5 | 765 | 848 | 15 | 4 / 3.2 | 2.4-2.7 |
| 4 | encoder, stream read, packet 16383 | 3 | 4.6 (4.5-4.7) | 434,226 | 1.08 | 2.4 | 0.5 | 765 | 851 | 15 | 4 / 3.1 | 2.5-3.0 |
| 4 | go bulk, raw read, packet 16383 | 3 | 10.9 (10.9-11.1) | 183,064 | 2.57 | 23.8 | 2.2 | 765 | 1608 | 15 | 4 / 1.5 | 2.3-3.3 |
| 8 | extension | 3 | 3.6 (3.6-4.4) | 560,108 |  | 1.5 | 0.4 | 805 | 842 | 12 | 8 / 6.6 | 2.6-3.6 |
| 8 | encoder, stream read | 3 | 5.0 (4.9-5.7) | 402,898 | 1.39 | 2.7 | 0.5 | 765 | 915 | 15 | 8 / 6.5 | 2.3-3.3 |
| 8 | encoder, stream read, packet 16383 | 3 | 4.3 (4.1-4.6) | 466,823 | 1.20 | 2.6 | 0.6 | 765 | 914 | 15 | 8 / 6.0 | 2.4-3.5 |
| 8 | go bulk, raw read, packet 16383 | 3 | 11.1 (11.1-11.3) | 179,461 | 3.12 | 25.0 | 2.2 | 765 | 1619 | 15 | 8 / 1.9 | 2.2-4.3 |

distinct checksums of what landed, fact at 5000000 rows: 1
distinct checksums of what landed, text at 2000000 rows: 1
distinct checksums of what landed, wide at 2000000 rows: 1
connections as the server saw them (variant, encrypted, packet size): [('encoder', 'TRUE', 4266), ('encoder', 'TRUE', 16362), ('extension', 'TRUE', 16362), ('go bulk', 'TRUE', 16362)]
