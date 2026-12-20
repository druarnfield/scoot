
### fact into heap

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 5 | 19.1 (17.3-24.5) | 261,158 |  | 1.9 | 0.1 | 378 | 386 | 5 | 1 / 1.0 | 5.7-14.1 |
| 1 | go bulk, driver read, packet 16383 | 5 | 52.6 (51.4-67.8) | 95,105 | 2.75 | 67.4 | 1.3 | 363 | 651 | 4 | 1 / 0.5 | 4.0-8.0 |
| 1 | go bulk, raw read | 5 | 36.1 (34.3-41.2) | 138,531 | 1.89 | 46.1 | 1.3 | 363 | 656 | 4 | 1 / 0.8 | 4.6-11.6 |
| 1 | go bulk, raw read, packet 16383 | 5 | 36.7 (32.0-39.6) | 136,254 | 1.92 | 45.4 | 1.3 | 363 | 658 | 4 | 1 / 0.7 | 4.0-10.9 |
| 1 | go copyin, driver read | 2 | 76.1 (75.6-76.7) | 65,677 | 3.98 | 98.4 | 1.3 | 362 | 675 | 4 | 1 / 0.6 | 5.2-7.8 |
| 4 | extension | 5 | 5.9 (5.3-13.9) | 844,415 |  | 2.3 | 0.4 | 378 | 389 | 5 | 4 / 3.6 | 3.6-6.0 |
| 4 | go bulk, driver read, packet 16383 | 5 | 23.9 (23.8-26.8) | 208,940 | 4.04 | 92.3 | 3.8 | 363 | 658 | 4 | 4 / 1.5 | 5.3-8.3 |
| 4 | go bulk, raw read | 5 | 19.6 (17.2-22.3) | 254,700 | 3.32 | 74.5 | 3.8 | 363 | 668 | 5 | 4 / 2.2 | 4.5-8.4 |
| 4 | go bulk, raw read, packet 16383 | 5 | 19.0 (16.3-23.5) | 263,742 | 3.20 | 65.1 | 3.7 | 363 | 678 | 4 | 4 / 2.0 | 5.0-9.5 |
| 4 | go copyin, driver read | 2 | 38.8 (37.3-40.3) | 128,939 | 6.56 | 140.7 | 3.6 | 362 | 673 | 5 | 4 / 1.5 | 7.0-10.8 |
| 8 | extension | 5 | 3.6 (2.8-6.9) | 1,387,056 |  | 2.1 | 0.6 | 377 | 394 | 5 | 8 / 7.0 | 5.2-10.2 |
| 8 | go bulk, driver read, packet 16383 | 5 | 22.6 (15.7-37.2) | 221,528 | 6.26 | 106.7 | 4.7 | 363 | 682 | 4 | 8 / 2.2 | 6.9-16.4 |
| 8 | go bulk, raw read | 5 | 15.7 (14.2-25.2) | 317,759 | 4.37 | 77.2 | 4.8 | 362 | 678 | 4 | 8 / 3.6 | 5.7-17.9 |
| 8 | go bulk, raw read, packet 16383 | 5 | 14.8 (10.7-45.7) | 337,673 | 4.11 | 70.1 | 4.7 | 363 | 680 | 4 | 8 / 3.0 | 6.7-16.4 |
| 8 | go copyin, driver read | 2 | 34.8 (34.2-35.4) | 143,742 | 9.65 | 156.1 | 4.5 | 363 | 698 | 4 | 8 / 2.4 | 13.4-15.3 |

### fact into pk

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 2 | 44.1 (39.6-48.5) | 114,651 |  | 2.7 | 0.1 | 378 | 387 | 52 | 1 / 0.9 | 5.4-9.0 |
| 1 | go bulk, raw read, packet 16383 | 2 | 73.9 (72.9-74.8) | 67,702 | 1.68 | 59.9 | 0.8 | 363 | 662 | 35 | 1 / 0.8 | 3.8-6.5 |
| 4 | extension | 2 | 23.3 (22.7-23.8) | 215,013 |  | 2.6 | 0.1 | 378 | 389 | 49 | 4 / 2.0 | 3.0-5.5 |
| 4 | go bulk, raw read, packet 16383 | 2 | 49.4 (39.0-59.8) | 105,957 | 2.12 | 103.8 | 2.1 | 362 | 710 | 40 | 4 / 1.8 | 3.5-8.6 |
| 8 | extension | 2 | 16.2 (15.7-16.8) | 308,135 |  | 2.3 | 0.1 | 377 | 394 | 48 | 8 / 3.1 | 4.8-7.0 |
| 8 | go bulk, raw read, packet 16383 | 2 | 33.2 (31.7-34.8) | 150,725 | 2.05 | 84.9 | 2.6 | 362 | 682 | 43 | 8 / 3.0 | 6.3-9.4 |

### fact into ncix

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 2 | 73.8 (70.6-77.0) | 67,852 |  | 3.0 | 0.0 | 378 | 388 | 597 | 1 / 1.0 | 3.5-6.4 |
| 1 | go bulk, raw read, packet 16383 | 2 | 69.6 (68.3-70.8) | 71,909 | 0.94 | 44.3 | 0.6 | 362 | 654 | 779 | 1 / 1.0 | 3.3-6.3 |
| 4 | extension | 2 | 83.5 (74.0-92.9) | 60,682 |  | 4.6 | 0.1 | 377 | 392 | 613 | 3 / 1.0 | 3.4-7.7 |
| 4 | go bulk, raw read, packet 16383 | 1 (1 failed) | 160.6 (160.6-160.6) | 31,135 | 1.92 | 58.2 | 0.4 | 363 | 667 | 1348 | 4 / 1.8 | 3.8-4.3 |
| 8 | extension | 2 | 86.7 (77.6-95.8) | 58,304 |  | 5.6 | 0.1 | 378 | 397 | 614 | 8 / 1.0 | 5.4-9.8 |
| 8 | go bulk, raw read, packet 16383 | 1 (1 failed) | 201.6 (201.6-201.6) | 24,800 | 2.33 | 63.4 | 0.3 | 363 | 665 | 1412 | 8 / 2.1 | 6.4-6.5 |

### fact into cci

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 2 | 57.6 (51.5-63.8) | 87,756 |  | 3.0 | 0.1 | 378 | 387 | 12 | 1 / 1.0 | 2.3-4.6 |
| 1 | go bulk, raw read, packet 16383 | 2 | 75.2 (73.3-77.1) | 66,555 | 1.30 | 72.7 | 1.0 | 363 | 655 | 3 | 1 / 0.9 | 2.2-5.5 |
| 4 | extension | 2 | 72.9 (70.2-75.5) | 68,724 |  | 4.0 | 0.1 | 378 | 392 | 11 | 4 / 1.0 | 4.1-6.2 |
| 4 | go bulk, raw read, packet 16383 | 2 | 74.8 (64.3-85.3) | 68,154 | 1.03 | 66.2 | 0.9 | 362 | 664 | 4 | 4 / 0.9 | 4.3-7.4 |
| 8 | extension | 2 | 82.1 (81.3-82.8) | 60,925 |  | 6.2 | 0.1 | 377 | 396 | 15 | 8 / 1.0 | 5.0-7.7 |
| 8 | go bulk, raw read, packet 16383 | 2 | 80.2 (76.1-84.3) | 62,499 | 0.98 | 74.3 | 0.9 | 363 | 667 | 4 | 8 / 0.9 | 5.0-6.1 |

### wide into heap

| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | extension | 3 | 26.8 (24.4-35.2) | 74,692 |  | 7.8 | 0.3 | 790 | 811 | 12 | 1 / 1.0 | 6.2-10.8 |
| 1 | go bulk, driver read, packet 16383 | 3 | 85.9 (68.3-107.4) | 23,279 | 3.21 | 116.1 | 1.4 | 775 | 1624 | 11 | 1 / 0.6 | 3.9-6.8 |
| 1 | go bulk, raw read, packet 16383 | 3 | 57.0 (54.0-86.0) | 35,084 | 2.13 | 110.0 | 1.9 | 775 | 1630 | 11 | 1 / 0.7 | 5.0-6.7 |
| 4 | extension | 3 | 10.0 (7.6-21.0) | 199,622 |  | 14.9 | 1.5 | 790 | 824 | 12 | 4 / 3.7 | 4.5-7.4 |
| 4 | go bulk, driver read, packet 16383 | 3 | 39.5 (38.4-48.6) | 50,642 | 3.94 | 143.9 | 3.6 | 775 | 1668 | 11 | 4 / 1.5 | 7.8-10.4 |
| 4 | go bulk, raw read, packet 16383 | 3 | 40.8 (31.2-48.5) | 48,995 | 4.07 | 235.4 | 5.2 | 775 | 1677 | 11 | 4 / 1.8 | 4.9-11.3 |
| 8 | extension | 3 | 8.4 (4.5-10.1) | 236,904 |  | 16.4 | 1.9 | 790 | 841 | 12 | 8 / 7.2 | 7.3-9.3 |
| 8 | go bulk, driver read, packet 16383 | 3 | 30.5 (28.6-41.1) | 65,534 | 3.62 | 142.1 | 4.7 | 775 | 1666 | 11 | 8 / 2.4 | 7.4-9.7 |
| 8 | go bulk, raw read, packet 16383 | 3 | 27.2 (20.9-27.4) | 73,645 | 3.22 | 124.7 | 5.1 | 775 | 1667 | 11 | 8 / 2.7 | 6.7-11.0 |

distinct checksums of what landed, fact at 5000000 rows: 1
distinct checksums of what landed, wide at 2000000 rows: 1
connections as the server saw them (variant, encrypted, packet size): [('extension', 'TRUE', 16362), ('go bulk', 'TRUE', 4266), ('go bulk', 'TRUE', 16362), ('go copyin', 'TRUE', 4266)]

## Full recovery (after a full backup), fact into heap, 8 connections
| conns | variant | runs | seconds median (min-max) | rows/s median | time / extension | CPU s | CPU cores | RSS before MiB | peak RSS MiB | log MiB | writers open / busy | 1-min load |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 8 | extension | 2 | 6.8 (6.5-7.1) | 736,312 |  | 3.0 | 0.4 | 378 | 394 | 351 | 8 / 6.5 | 10.7-12.7 |
| 8 | go bulk, raw read, packet 16383 | 2 | 21.4 (20.1-22.8) | 234,480 | 3.15 | 90.1 | 4.2 | 363 | 689 | 352 | 8 / 3.2 | 9.9-13.3 |

