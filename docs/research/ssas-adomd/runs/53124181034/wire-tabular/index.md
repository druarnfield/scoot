| scenario | connections | messages to the server | to the client | bytes to the server | to the client | OPTIONS sent | OPTIONS received | types received | records to the client, most data in one |
|---|---|---|---|---|---|---|---|---|---|
| a-connect-net8 | 1 | 2 | 1 | 832 | 632 | `10 00 00 00` ×1, `11 00 00 00` ×1 | `10 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-default-net8 | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| a-integrity-net8 | 1 | 2 | 1 | 868 | 632 | `10 00 00 00` ×1, `11 00 00 00` ×1 | `10 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-none-net8 | 1 | 1 | 0 | 584 | 0 | `10 00 00 00` ×1 |  |  | 0 |
| b-connect-net8 | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| b-default-net8 | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| b-integrity-net8 | 1 | 7 | 7 | 6632 | 11324 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| b-none-net8 | 1 | 1 | 0 | 584 | 0 | `10 00 00 00` ×1 |  |  | 0 |
| connect-net48-cancel-early | 2 | 11 | 11 | 8328 | 5410864 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×738 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net48-cancel-mid | 2 | 11 | 11 | 8328 | 23908544 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3272 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net48-cellset | 1 | 7 | 7 | 6560 | 13216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-close-halfway | 1 | 7 | 7 | 5896 | 54239492 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-close-keep | 1 | 5 | 5 | 3700 | 9704 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7187 |
| connect-net48-dax-fault | 1 | 7 | 7 | 5708 | 10808 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-dax-late-fault | 1 | 7 | 7 | 5788 | 1471920 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-dax-types | 1 | 7 | 7 | 7144 | 12208 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-long | 1 | 7 | 7 | 5896 | 54239492 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-mdx-empty | 1 | 7 | 7 | 5780 | 10652 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-mdx-fault | 1 | 7 | 7 | 5732 | 10292 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-mdx-twice | 1 | 8 | 8 | 8352 | 12448 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7187 |
| connect-net48-mdx-types | 1 | 7 | 7 | 6500 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-open-close | 1 | 6 | 6 | 4648 | 9932 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7187 |
| connect-net48-schema | 1 | 7 | 7 | 5692 | 11592 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7187 |
| connect-net48-timeout | 1 | 7 | 7 | 5928 | 3671828 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×501 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-cancel-early | 2 | 11 | 11 | 8320 | 4976532 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×679 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net8-cancel-mid | 2 | 11 | 11 | 8320 | 26462196 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3622 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net8-cellset | 1 | 7 | 7 | 6552 | 13216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-close-halfway | 1 | 7 | 7 | 5892 | 54239496 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-close-keep | 1 | 5 | 5 | 3696 | 9704 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7186 |
| connect-net8-dax-fault | 1 | 7 | 7 | 5704 | 10804 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-dax-late-fault | 1 | 7 | 7 | 5780 | 1471920 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-dax-types | 1 | 7 | 7 | 7136 | 12212 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-long | 1 | 7 | 7 | 5892 | 54239492 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7428 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-mdx-empty | 1 | 7 | 7 | 5776 | 10652 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-mdx-fault | 1 | 7 | 7 | 5728 | 10292 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-mdx-twice | 1 | 8 | 8 | 8348 | 12444 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7186 |
| connect-net8-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-open-close | 1 | 6 | 6 | 4644 | 9932 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7186 |
| connect-net8-schema | 1 | 7 | 7 | 5688 | 11592 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting1-mdx-types | 1 | 7 | 7 | 6496 | 11188 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting2-mdx-types | 1 | 7 | 7 | 6496 | 48092 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting3-mdx-types | 1 | 7 | 7 | 6496 | 48092 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting4-mdx-types | 1 | 7 | 7 | 6496 | 11192 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7186 |
| connect-net8-setting5-mdx-types | 1 | 7 | 7 | 6496 | 48092 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-timeout | 1 | 7 | 7 | 5924 | 3927052 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×536 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-uncompressed-long | 1 | 7 | 7 | 5892 | 802769580 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×109967 | `text/xml` ×7 | 7288 |
| default-net48-cancel-mid | 2 | 11 | 11 | 8540 | 23410700 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3204 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| default-net48-long | 1 | 7 | 7 | 6032 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| default-net48-mdx-types | 1 | 7 | 7 | 6636 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| default-net48-open-close | 1 | 6 | 6 | 4764 | 10044 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7207 |
| default-net8-cancel-mid | 2 | 11 | 11 | 8532 | 27504200 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3765 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| default-net8-long | 1 | 7 | 7 | 6028 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| default-net8-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| default-net8-open-close | 1 | 6 | 6 | 4760 | 10048 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7206 |
| integrity-net48-cancel-early | 2 | 11 | 11 | 8540 | 5363324 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×732 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net48-cancel-mid | 2 | 11 | 11 | 8540 | 22897684 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3134 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net48-cellset | 1 | 7 | 7 | 6696 | 13368 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-close-halfway | 1 | 7 | 7 | 6032 | 54388860 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-close-keep | 1 | 5 | 5 | 3796 | 9796 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7207 |
| integrity-net48-dax-fault | 1 | 7 | 7 | 5844 | 10936 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-dax-late-fault | 1 | 7 | 7 | 5924 | 1476052 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-dax-types | 1 | 7 | 7 | 7280 | 12340 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-long | 1 | 7 | 7 | 6032 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-mdx-empty | 1 | 7 | 7 | 5916 | 10784 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-mdx-fault | 1 | 7 | 7 | 5868 | 10420 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-mdx-twice | 1 | 8 | 8 | 8508 | 12596 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7207 |
| integrity-net48-mdx-types | 1 | 7 | 7 | 6636 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-open-close | 1 | 6 | 6 | 4764 | 10044 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7207 |
| integrity-net48-schema | 1 | 7 | 7 | 5828 | 11724 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7207 |
| integrity-net48-timeout | 1 | 7 | 7 | 6064 | 3463716 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×473 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-cancel-early | 2 | 11 | 11 | 8532 | 4248296 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×579 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net8-cancel-mid | 2 | 11 | 11 | 8532 | 24329280 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3330 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net8-cellset | 1 | 7 | 7 | 6688 | 13368 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×1 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-close-halfway | 1 | 7 | 7 | 6028 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-close-keep | 1 | 5 | 5 | 3792 | 9796 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7206 |
| integrity-net8-dax-fault | 1 | 7 | 7 | 5840 | 10936 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-dax-late-fault | 1 | 7 | 7 | 5916 | 1476056 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-dax-types | 1 | 7 | 7 | 7272 | 12340 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-long | 1 | 7 | 7 | 6028 | 54388856 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×7449 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-mdx-empty | 1 | 7 | 7 | 5912 | 10788 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-mdx-fault | 1 | 7 | 7 | 5864 | 10420 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-mdx-twice | 1 | 8 | 8 | 8504 | 12600 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7206 |
| integrity-net8-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-open-close | 1 | 6 | 6 | 4760 | 10052 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7206 |
| integrity-net8-schema | 1 | 7 | 7 | 5824 | 11728 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting1-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting2-mdx-types | 1 | 7 | 7 | 6632 | 48320 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting3-mdx-types | 1 | 7 | 7 | 6632 | 48320 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting4-mdx-types | 1 | 7 | 7 | 6632 | 11320 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7206 |
| integrity-net8-setting5-mdx-types | 1 | 7 | 7 | 6632 | 48320 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-timeout | 1 | 7 | 7 | 6060 | 3437528 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×469 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-uncompressed-long | 1 | 7 | 7 | 6028 | 804978712 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×110269 | `text/xml` ×7 | 7288 |
