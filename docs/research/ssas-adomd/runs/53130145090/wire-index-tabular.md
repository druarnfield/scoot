| scenario | connections | messages to the server | to the client | bytes to the server | to the client | OPTIONS sent | OPTIONS received | types received | records to the client, most data in one |
|---|---|---|---|---|---|---|---|---|---|
| a-connect-net8 | 1 | 2 | 1 | 832 | 632 | `10 00 00 00` ×1, `11 00 00 00` ×1 | `10 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-default-net8 | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| a-integrity-net8 | 1 | 2 | 1 | 868 | 632 | `10 00 00 00` ×1, `11 00 00 00` ×1 | `10 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-none-net8 | 1 | 1 | 0 | 584 | 0 | `10 00 00 00` ×1 |  |  | 0 |
| b-connect-net8 | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| b-default-net8 | 1 | 7 | 7 | 6632 | 11324 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| b-integrity-net8 | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| b-none-net8 | 1 | 1 | 0 | 584 | 0 | `10 00 00 00` ×1 |  |  | 0 |
| connect-net48-cancel-early | 2 | 11 | 11 | 8328 | 4750280 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×648 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net48-cancel-mid | 2 | 11 | 11 | 8328 | 23997196 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3284 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net48-cellset | 1 | 7 | 7 | 6560 | 13220 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-close-halfway | 1 | 7 | 7 | 5896 | 54239496 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-close-keep | 1 | 5 | 5 | 3700 | 9704 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7187 |
| connect-net48-dax-fault | 1 | 7 | 7 | 5708 | 10804 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-dax-late-fault | 1 | 7 | 7 | 5788 | 1471920 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-dax-types | 1 | 7 | 7 | 7144 | 12208 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-long | 1 | 7 | 7 | 5896 | 54239492 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-mdx-empty | 1 | 7 | 7 | 5780 | 10652 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-mdx-fault | 1 | 7 | 7 | 5732 | 10288 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-mdx-twice | 1 | 8 | 8 | 8352 | 12444 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7187 |
| connect-net48-mdx-types | 1 | 7 | 7 | 6500 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-open-close | 1 | 6 | 6 | 4648 | 9936 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7187 |
| connect-net48-schema | 1 | 7 | 7 | 5692 | 11588 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-timeout | 1 | 7 | 7 | 5928 | 4071508 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×556 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-cancel-early | 2 | 11 | 11 | 8320 | 4824560 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×658 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net8-cancel-mid | 2 | 11 | 11 | 8320 | 24912588 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3410 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net8-cellset | 1 | 7 | 7 | 6552 | 13220 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-close-halfway | 1 | 7 | 7 | 5892 | 54239492 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-close-keep | 1 | 5 | 5 | 3696 | 9708 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7186 |
| connect-net8-dax-fault | 1 | 7 | 7 | 5704 | 10804 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-dax-late-fault | 1 | 7 | 7 | 5780 | 1471924 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-dax-types | 1 | 7 | 7 | 7136 | 12208 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-long | 1 | 7 | 7 | 5892 | 54239492 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-mdx-empty | 1 | 7 | 7 | 5776 | 10652 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-mdx-fault | 1 | 7 | 7 | 5728 | 10288 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-mdx-twice | 1 | 8 | 8 | 8348 | 12444 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7186 |
| connect-net8-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-open-close | 1 | 6 | 6 | 4644 | 9932 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7186 |
| connect-net8-schema | 1 | 7 | 7 | 5688 | 11588 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting1-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting2-mdx-types | 1 | 7 | 7 | 6496 | 48092 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting3-mdx-types | 1 | 7 | 7 | 6496 | 48092 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting4-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting5-mdx-types | 1 | 7 | 7 | 6496 | 48092 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting6-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting7-mdx-types | 1 | 7 | 7 | 6496 | 11192 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-timeout | 1 | 7 | 7 | 5924 | 3230920 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×441 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-uncompressed-long | 1 | 7 | 7 | 5892 | 802769580 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×109967 | `text/xml` ×7 | 7288 |
| default-net48-cancel-mid | 2 | 11 | 11 | 8540 | 22223700 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3041 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| default-net48-long | 1 | 7 | 7 | 6032 | 54388860 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| default-net48-mdx-types | 1 | 7 | 7 | 6636 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| default-net48-open-close | 1 | 6 | 6 | 4764 | 10048 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7207 |
| default-net8-cancel-mid | 2 | 11 | 11 | 8532 | 23679100 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3241 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| default-net8-long | 1 | 7 | 7 | 6028 | 54388860 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| default-net8-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| default-net8-open-close | 1 | 6 | 6 | 4760 | 10044 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7206 |
| integrity-net48-cancel-early | 2 | 11 | 11 | 8540 | 4175872 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×569 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net48-cancel-mid | 2 | 11 | 11 | 8540 | 23305308 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3189 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net48-cellset | 1 | 7 | 7 | 6696 | 13372 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-close-halfway | 1 | 7 | 7 | 6032 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-close-keep | 1 | 5 | 5 | 3796 | 9796 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7207 |
| integrity-net48-dax-fault | 1 | 7 | 7 | 5844 | 10936 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-dax-late-fault | 1 | 7 | 7 | 5924 | 1476060 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-dax-types | 1 | 7 | 7 | 7280 | 12340 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-long | 1 | 7 | 7 | 6032 | 54388860 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-mdx-empty | 1 | 7 | 7 | 5916 | 10784 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-mdx-fault | 1 | 7 | 7 | 5868 | 10420 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-mdx-twice | 1 | 8 | 8 | 8508 | 12596 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7207 |
| integrity-net48-mdx-types | 1 | 7 | 7 | 6636 | 11324 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-open-close | 1 | 6 | 6 | 4764 | 10044 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7207 |
| integrity-net48-schema | 1 | 7 | 7 | 5828 | 11720 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-timeout | 1 | 7 | 7 | 6064 | 2015064 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×274 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-cancel-early | 2 | 11 | 11 | 8532 | 4818904 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×657 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net8-cancel-mid | 2 | 11 | 11 | 8532 | 24240312 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3318 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net8-cellset | 1 | 7 | 7 | 6688 | 13372 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-close-halfway | 1 | 7 | 7 | 6028 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-close-keep | 1 | 5 | 5 | 3792 | 9796 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7206 |
| integrity-net8-dax-fault | 1 | 7 | 7 | 5840 | 10940 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-dax-late-fault | 1 | 7 | 7 | 5916 | 1476052 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-dax-types | 1 | 7 | 7 | 7272 | 12340 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-long | 1 | 7 | 7 | 6028 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-mdx-empty | 1 | 7 | 7 | 5912 | 10784 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-mdx-fault | 1 | 7 | 7 | 5864 | 10420 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-mdx-twice | 1 | 8 | 8 | 8504 | 12596 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7206 |
| integrity-net8-mdx-types | 1 | 7 | 7 | 6632 | 11324 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-open-close | 1 | 6 | 6 | 4760 | 10044 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7206 |
| integrity-net8-schema | 1 | 7 | 7 | 5824 | 11720 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting1-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting2-mdx-types | 1 | 7 | 7 | 6632 | 48320 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting3-mdx-types | 1 | 7 | 7 | 6632 | 48320 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting4-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting5-mdx-types | 1 | 7 | 7 | 6632 | 48320 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting6-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting7-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-timeout | 1 | 7 | 7 | 6060 | 3451292 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×471 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| scoot-sx-xpress-long | 1 | 5 | 5 | 2584 | 14675208 | `00 00 00 00` ×1, `01 00 00 00` ×2, `19 00 00 00` ×2 | `00 00 00 00` ×3, `18 00 00 00` ×2, `` ×2010 | `application/sx+xpress` ×2, `text/xml` ×3 | 7288 |
| scoot-text-long | 1 | 5 | 5 | 2584 | 804935828 | `00 00 00 00` ×1, `01 00 00 00` ×4 | `00 00 00 00` ×5, `` ×110264 | `text/xml` ×5 | 7288 |
| scoot-xpress-long | 1 | 5 | 5 | 2584 | 54380220 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5, `` ×7449 | `application/xml+xpress` ×4, `text/xml` ×1 | 7288 |
