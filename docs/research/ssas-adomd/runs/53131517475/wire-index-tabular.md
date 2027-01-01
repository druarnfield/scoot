| scenario | connections | messages to the server | to the client | bytes to the server | to the client | OPTIONS sent | OPTIONS received | types received | records to the client, most data in one |
|---|---|---|---|---|---|---|---|---|---|
| a-connect-net8 | 1 | 2 | 1 | 832 | 632 | `10 00 00 00` ×1, `11 00 00 00` ×1 | `10 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-default-net8 | 1 | 7 | 7 | 6632 | 11324 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| a-integrity-net8 | 1 | 2 | 1 | 868 | 632 | `10 00 00 00` ×1, `11 00 00 00` ×1 | `10 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-none-net8 | 1 | 1 | 0 | 584 | 0 | `10 00 00 00` ×1 |  |  | 0 |
| b-connect-net8 | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| b-default-net8 | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| b-integrity-net8 | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| b-none-net8 | 1 | 1 | 0 | 584 | 0 | `10 00 00 00` ×1 |  |  | 0 |
| connect-net48-cancel-early | 2 | 11 | 11 | 8328 | 3125060 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×425 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net48-cancel-mid | 2 | 11 | 11 | 8328 | 17643728 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×2414 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net48-cellset | 1 | 7 | 7 | 6560 | 13220 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-close-halfway | 1 | 7 | 7 | 5896 | 54239492 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-close-keep | 1 | 5 | 5 | 3700 | 9708 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7187 |
| connect-net48-dax-fault | 1 | 7 | 7 | 5708 | 10804 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-dax-late-fault | 1 | 7 | 7 | 5788 | 1471920 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-dax-types | 1 | 7 | 7 | 7144 | 12208 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-long | 1 | 7 | 7 | 5896 | 54239496 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-mdx-empty | 1 | 7 | 7 | 5780 | 10652 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-mdx-fault | 1 | 7 | 7 | 5732 | 10288 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-mdx-twice | 1 | 8 | 8 | 8352 | 12444 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7187 |
| connect-net48-mdx-types | 1 | 7 | 7 | 6500 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-open-close | 1 | 6 | 6 | 4648 | 9932 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7187 |
| connect-net48-schema | 1 | 7 | 7 | 5692 | 11596 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-timeout | 1 | 7 | 7 | 5928 | 1810392 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×246 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-cancel-early | 2 | 11 | 11 | 8320 | 2974284 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×404 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net8-cancel-mid | 2 | 11 | 11 | 8320 | 18372796 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×2514 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net8-cellset | 1 | 7 | 7 | 6552 | 13220 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-close-halfway | 1 | 7 | 7 | 5892 | 54239492 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-close-keep | 1 | 5 | 5 | 3696 | 9704 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7186 |
| connect-net8-dax-fault | 1 | 7 | 7 | 5704 | 10804 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-dax-late-fault | 1 | 7 | 7 | 5780 | 1471920 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-dax-types | 1 | 7 | 7 | 7136 | 12208 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-long | 1 | 7 | 7 | 5892 | 54239496 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-mdx-empty | 1 | 7 | 7 | 5776 | 10652 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-mdx-fault | 1 | 7 | 7 | 5728 | 10288 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-mdx-twice | 1 | 8 | 8 | 8348 | 12444 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7186 |
| connect-net8-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-open-close | 1 | 6 | 6 | 4644 | 9932 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7186 |
| connect-net8-schema | 1 | 7 | 7 | 5688 | 11596 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting1-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting2-mdx-types | 1 | 7 | 7 | 6496 | 48092 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting3-mdx-types | 1 | 7 | 7 | 6496 | 48092 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting4-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting5-mdx-types | 1 | 7 | 7 | 6496 | 48092 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting6-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting7-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-timeout | 1 | 7 | 7 | 5924 | 1114824 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×151 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-uncompressed-long | 1 | 7 | 7 | 5892 | 802769580 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×109967 | `text/xml` ×7 | 7288 |
| default-net48-cancel-mid | 2 | 11 | 11 | 8540 | 15968464 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×2184 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| default-net48-long | 1 | 7 | 7 | 6032 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| default-net48-mdx-types | 1 | 7 | 7 | 6636 | 11324 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| default-net48-open-close | 1 | 6 | 6 | 4764 | 10044 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7207 |
| default-net8-cancel-mid | 2 | 11 | 11 | 8532 | 17927700 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×2453 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| default-net8-long | 1 | 7 | 7 | 6028 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| default-net8-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| default-net8-open-close | 1 | 6 | 6 | 4760 | 10052 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7206 |
| integrity-net48-cancel-early | 2 | 11 | 11 | 8540 | 2692160 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×366 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net48-cancel-mid | 2 | 11 | 11 | 8540 | 17736804 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×2427 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net48-cellset | 1 | 7 | 7 | 6696 | 13376 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-close-halfway | 1 | 7 | 7 | 6032 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-close-keep | 1 | 5 | 5 | 3796 | 9796 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7207 |
| integrity-net48-dax-fault | 1 | 7 | 7 | 5844 | 10936 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-dax-late-fault | 1 | 7 | 7 | 5924 | 1476052 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-dax-types | 1 | 7 | 7 | 7280 | 12340 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-long | 1 | 7 | 7 | 6032 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-mdx-empty | 1 | 7 | 7 | 5916 | 10784 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-mdx-fault | 1 | 7 | 7 | 5868 | 10424 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-mdx-twice | 1 | 8 | 8 | 8508 | 12600 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7207 |
| integrity-net48-mdx-types | 1 | 7 | 7 | 6636 | 11328 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-open-close | 1 | 6 | 6 | 4764 | 10044 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7207 |
| integrity-net48-schema | 1 | 7 | 7 | 5828 | 11728 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-timeout | 1 | 7 | 7 | 6064 | 1744456 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×237 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-cancel-early | 2 | 11 | 11 | 8532 | 3206728 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×436 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net8-cancel-mid | 2 | 11 | 11 | 8532 | 17004840 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×2326 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net8-cellset | 1 | 7 | 7 | 6688 | 13372 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-close-halfway | 1 | 7 | 7 | 6028 | 54388860 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-close-keep | 1 | 5 | 5 | 3792 | 9796 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7206 |
| integrity-net8-dax-fault | 1 | 7 | 7 | 5840 | 10936 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-dax-late-fault | 1 | 7 | 7 | 5916 | 1476056 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-dax-types | 1 | 7 | 7 | 7272 | 12340 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-long | 1 | 7 | 7 | 6028 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-mdx-empty | 1 | 7 | 7 | 5912 | 10788 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-mdx-fault | 1 | 7 | 7 | 5864 | 10420 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-mdx-twice | 1 | 8 | 8 | 8504 | 12596 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7206 |
| integrity-net8-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-open-close | 1 | 6 | 6 | 4760 | 10044 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7206 |
| integrity-net8-schema | 1 | 7 | 7 | 5824 | 11724 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting1-mdx-types | 1 | 7 | 7 | 6632 | 11324 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting2-mdx-types | 1 | 7 | 7 | 6632 | 48320 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting3-mdx-types | 1 | 7 | 7 | 6632 | 48320 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting4-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting5-mdx-types | 1 | 7 | 7 | 6632 | 48320 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting6-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting7-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-timeout | 1 | 7 | 7 | 6060 | 1700388 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×231 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| scoot-sx-xpress-long | 1 | 5 | 5 | 2584 | 14675208 | `00 00 00 00` ×1, `01 00 00 00` ×2, `19 00 00 00` ×2 | `00 00 00 00` ×3, `18 00 00 00` ×2, `` ×2010 | `application/sx+xpress` ×2, `text/xml` ×3 | 7288 |
| scoot-text-long | 1 | 5 | 5 | 2584 | 804935828 | `00 00 00 00` ×1, `01 00 00 00` ×4 | `00 00 00 00` ×5, `` ×110264 | `text/xml` ×5 | 7288 |
| scoot-xpress-long | 1 | 5 | 5 | 2584 | 54380220 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5, `` ×7449 | `application/xml+xpress` ×4, `text/xml` ×1 | 7288 |
