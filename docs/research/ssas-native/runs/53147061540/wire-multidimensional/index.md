| scenario | connections | messages to the server | to the client | bytes to the server | to the client | OPTIONS sent | OPTIONS received | types received | records to the client, most data in one |
|---|---|---|---|---|---|---|---|---|---|
| a-connect-spaced | 1 | 2 | 1 | 828 | 632 | `18 00 00 00` ×1, `19 00 00 00` ×1 | `18 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-connect | 1 | 4 | 4 | 2544 | 3792 | `18 00 00 00` ×1, `19 00 00 00` ×3, `` ×1 | `18 00 00 00` ×4 | `application/sx+xpress` ×3, `text/xml` ×1 | 2067 |
| a-default-cancel-mid | 2 | 11 | 11 | 8032 | 9911096 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×1356 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| a-default-long | 1 | 9 | 9 | 7296 | 105461096 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×14444 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| a-default-open-close | 1 | 7 | 7 | 5040 | 8224 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2146 |
| a-default | 1 | 9 | 9 | 8536 | 34784 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| a-integrity-spaced | 1 | 2 | 1 | 868 | 632 | `18 00 00 00` ×1, `19 00 00 00` ×1 | `18 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-integrity | 1 | 4 | 4 | 2548 | 3792 | `18 00 00 00` ×1, `19 00 00 00` ×3, `` ×1 | `18 00 00 00` ×4 | `application/sx+xpress` ×3, `text/xml` ×1 | 2067 |
| ado-mdx-types | 1 | 8 | 8 | 6604 | 9540 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2126 |
| b-connect-spaced | 1 | 9 | 9 | 8316 | 34560 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| b-connect | 1 | 4 | 4 | 2544 | 3792 | `18 00 00 00` ×1, `19 00 00 00` ×3, `` ×1 | `18 00 00 00` ×4 | `application/sx+xpress` ×3, `text/xml` ×1 | 2067 |
| b-default-cancel-mid | 2 | 11 | 11 | 8032 | 10007144 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×1369 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| b-default-long | 1 | 9 | 9 | 7296 | 105461096 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×14444 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| b-default-open-close | 1 | 7 | 7 | 5040 | 8224 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2146 |
| b-default | 1 | 9 | 9 | 8536 | 34780 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| b-integrity-spaced | 1 | 9 | 9 | 8536 | 34780 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| b-integrity | 1 | 4 | 4 | 2548 | 3792 | `18 00 00 00` ×1, `19 00 00 00` ×3, `` ×1 | `18 00 00 00` ×4 | `application/sx+xpress` ×3, `text/xml` ×1 | 2067 |
| connect-net48-cancel-early | 2 | 11 | 11 | 7752 | 9900 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×4 | 2126 |
| connect-net48-cancel-mid | 2 | 11 | 11 | 7752 | 9069852 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×1241 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| connect-net48-close-halfway | 1 | 9 | 9 | 7076 | 105171584 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×14405 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| connect-net48-dax-fault | 1 | 8 | 8 | 5784 | 9560 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2126 |
| connect-net48-dax-late-fault | 1 | 8 | 8 | 5860 | 1144712 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8, `` ×155 | `application/sx+xpress` ×7, `text/xml` ×1 | 7288 |
| connect-net48-dax-types | 1 | 8 | 8 | 7172 | 10540 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2397 |
| connect-net48-long | 1 | 9 | 9 | 7076 | 105171588 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×14405 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| connect-net48-mdx-empty | 1 | 9 | 9 | 6900 | 33668 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| connect-net48-mdx-fault | 1 | 8 | 8 | 5804 | 8664 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2126 |
| connect-net48-mdx-twice | 1 | 11 | 11 | 11772 | 61020 | `18 00 00 00` ×1, `19 00 00 00` ×10, `` ×2 | `18 00 00 00` ×11, `` ×6 | `application/sx+xpress` ×10, `text/xml` ×1 | 7288 |
| connect-net48-mdx-types | 1 | 9 | 9 | 8316 | 34564 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| connect-net48-open-close | 1 | 7 | 7 | 4860 | 8100 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2126 |
| connect-net48-schema | 1 | 9 | 9 | 6580 | 21884 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 7166 |
| connect-net48-timeout | 1 | 8 | 8 | 5952 | 4664596 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8, `` ×637 | `application/sx+xpress` ×7, `text/xml` ×1 | 7288 |
| connect-net8-cancel-mid | 2 | 11 | 11 | 7752 | 9373176 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×1282 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| connect-net8-dax-types | 1 | 8 | 8 | 7172 | 10540 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2397 |
| connect-net8-long | 1 | 9 | 9 | 7076 | 105171584 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×14405 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| connect-net8-mdx-twice | 1 | 11 | 11 | 11772 | 61020 | `18 00 00 00` ×1, `19 00 00 00` ×10, `` ×2 | `18 00 00 00` ×11, `` ×6 | `application/sx+xpress` ×10, `text/xml` ×1 | 7288 |
| connect-net8-mdx-types | 1 | 9 | 9 | 8316 | 34560 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| connect-net8-open-close | 1 | 7 | 7 | 4860 | 8100 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2126 |
| format-binary-compression-compressed-mdx-types | 1 | 9 | 9 | 8316 | 34560 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| format-binary-compression-none-long | 1 | 9 | 9 | 7076 | 446052172 | `08 00 00 00` ×1, `09 00 00 00` ×8, `` ×2 | `08 00 00 00` ×9, `` ×61101 | `application/sx` ×8, `text/xml` ×1 | 7288 |
| format-binary-compression-none-mdx-types | 1 | 9 | 9 | 8316 | 214952 | `08 00 00 00` ×1, `09 00 00 00` ×8, `` ×2 | `08 00 00 00` ×9, `` ×28 | `application/sx` ×8, `text/xml` ×1 | 7288 |
| format-binary-compression-unset-mdx-types | 1 | 9 | 9 | 8316 | 34560 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| format-unset-compression-compressed-mdx-types | 1 | 9 | 9 | 8316 | 34560 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| format-unset-compression-none-mdx-types | 1 | 9 | 9 | 8316 | 214952 | `08 00 00 00` ×1, `09 00 00 00` ×8, `` ×2 | `08 00 00 00` ×9, `` ×28 | `application/sx` ×8, `text/xml` ×1 | 7288 |
| format-unset-compression-unset-mdx-types | 1 | 9 | 9 | 8316 | 34560 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| format-xml-compression-compressed-mdx-types | 1 | 9 | 9 | 8316 | 25448 | `10 00 00 00` ×1, `11 00 00 00` ×8, `` ×2 | `10 00 00 00` ×9, `` ×3 | `application/xml+xpress` ×8, `text/xml` ×1 | 7288 |
| format-xml-compression-none-mdx-types | 1 | 9 | 9 | 8316 | 177420 | `00 00 00 00` ×1, `01 00 00 00` ×8, `` ×2 | `00 00 00 00` ×9, `` ×21 | `text/xml` ×9 | 7288 |
| format-xml-compression-unset-mdx-types | 1 | 9 | 9 | 8316 | 25448 | `10 00 00 00` ×1, `11 00 00 00` ×8, `` ×2 | `10 00 00 00` ×9, `` ×3 | `application/xml+xpress` ×8, `text/xml` ×1 | 7288 |
| integrity-net48-cancel-early | 2 | 11 | 11 | 8032 | 10092 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×4 | 2146 |
| integrity-net48-cancel-mid | 2 | 11 | 11 | 8032 | 11312836 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×1548 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| integrity-net48-close-halfway | 1 | 9 | 9 | 7296 | 105461104 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×14444 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| integrity-net48-dax-fault | 1 | 8 | 8 | 5984 | 9704 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2146 |
| integrity-net48-dax-late-fault | 1 | 8 | 8 | 6060 | 1147992 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8, `` ×156 | `application/sx+xpress` ×7, `text/xml` ×1 | 7288 |
| integrity-net48-dax-types | 1 | 8 | 8 | 7372 | 10688 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2417 |
| integrity-net48-long | 1 | 9 | 9 | 7296 | 105461096 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×14444 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| integrity-net48-mdx-empty | 1 | 9 | 9 | 7120 | 33896 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| integrity-net48-mdx-fault | 1 | 8 | 8 | 6004 | 8804 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2146 |
| integrity-net48-mdx-twice | 1 | 11 | 11 | 12032 | 61344 | `18 00 00 00` ×1, `19 00 00 00` ×10, `` ×2 | `18 00 00 00` ×11, `` ×6 | `application/sx+xpress` ×10, `text/xml` ×1 | 7288 |
| integrity-net48-mdx-types | 1 | 9 | 9 | 8536 | 34784 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×3 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| integrity-net48-open-close | 1 | 7 | 7 | 5040 | 8224 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2146 |
| integrity-net48-schema | 1 | 9 | 9 | 6800 | 22048 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 7186 |
| integrity-net48-timeout | 1 | 8 | 8 | 6152 | 4485712 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8, `` ×613 | `application/sx+xpress` ×7, `text/xml` ×1 | 7288 |
| values-msolap | 86 | 749 | 749 | 577188 | 3722552 | `18 00 00 00` ×86, `19 00 00 00` ×663, `` ×172 | `18 00 00 00` ×749, `` ×368 | `application/sx+xpress` ×663, `text/xml` ×86 | 7288 |
