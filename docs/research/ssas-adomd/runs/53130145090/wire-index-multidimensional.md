| scenario | connections | messages to the server | to the client | bytes to the server | to the client | OPTIONS sent | OPTIONS received | types received | records to the client, most data in one |
|---|---|---|---|---|---|---|---|---|---|
| a-connect-net8 | 1 | 2 | 1 | 832 | 632 | `10 00 00 00` ×1, `11 00 00 00` ×1 | `10 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-default-net8 | 1 | 7 | 7 | 6640 | 11216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| a-integrity-net8 | 1 | 2 | 1 | 868 | 632 | `10 00 00 00` ×1, `11 00 00 00` ×1 | `10 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-none-net8 | 1 | 1 | 0 | 584 | 0 | `10 00 00 00` ×1 |  |  | 0 |
| b-connect-net8 | 1 | 7 | 7 | 6504 | 11084 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| b-default-net8 | 1 | 7 | 7 | 6640 | 11216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| b-integrity-net8 | 1 | 7 | 7 | 6640 | 11216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| b-none-net8 | 1 | 1 | 0 | 584 | 0 | `10 00 00 00` ×1 |  |  | 0 |
| connect-net48-cancel-early | 2 | 11 | 11 | 8328 | 4533540 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×618 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net48-cancel-mid | 2 | 11 | 11 | 8328 | 21306260 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×2916 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net48-cellset | 1 | 7 | 7 | 6564 | 27652 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×3 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-close-halfway | 1 | 7 | 7 | 5892 | 125336192 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17167 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-close-keep | 1 | 5 | 5 | 3696 | 9600 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7084 |
| connect-net48-dax-fault | 1 | 7 | 7 | 5704 | 10712 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7084 |
| connect-net48-dax-late-fault | 1 | 7 | 7 | 5780 | 1471816 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-dax-types | 1 | 7 | 7 | 7136 | 12104 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7084 |
| connect-net48-long | 1 | 7 | 7 | 5892 | 125336196 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17167 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net48-mdx-empty | 1 | 7 | 7 | 5788 | 10548 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7084 |
| connect-net48-mdx-fault | 1 | 7 | 7 | 5728 | 10192 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7084 |
| connect-net48-mdx-twice | 1 | 8 | 8 | 8372 | 12340 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7084 |
| connect-net48-mdx-types | 1 | 7 | 7 | 6508 | 11084 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7084 |
| connect-net48-open-close | 1 | 6 | 6 | 4644 | 9828 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7084 |
| connect-net48-schema | 1 | 7 | 7 | 5688 | 11792 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7084 |
| connect-net48-timeout | 1 | 7 | 7 | 5924 | 2909252 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×397 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-cancel-early | 2 | 11 | 11 | 8312 | 3749652 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×511 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net8-cancel-mid | 2 | 11 | 11 | 8312 | 25590412 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3503 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| connect-net8-cellset | 1 | 7 | 7 | 6564 | 27656 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×3 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-close-halfway | 1 | 7 | 7 | 5880 | 125336192 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17167 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-close-keep | 1 | 5 | 5 | 3696 | 9600 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7083 |
| connect-net8-dax-fault | 1 | 7 | 7 | 5704 | 10712 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-dax-late-fault | 1 | 7 | 7 | 5780 | 1471816 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-dax-types | 1 | 7 | 7 | 7136 | 12108 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-long | 1 | 7 | 7 | 5880 | 125336192 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17167 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| connect-net8-mdx-empty | 1 | 7 | 7 | 5784 | 10548 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-mdx-fault | 1 | 7 | 7 | 5724 | 10192 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-mdx-twice | 1 | 8 | 8 | 8364 | 12344 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7083 |
| connect-net8-mdx-types | 1 | 7 | 7 | 6504 | 11084 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-open-close | 1 | 6 | 6 | 4644 | 9832 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7083 |
| connect-net8-schema | 1 | 7 | 7 | 5688 | 11788 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-setting1-mdx-types | 1 | 7 | 7 | 6504 | 11084 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-setting2-mdx-types | 1 | 7 | 7 | 6504 | 47936 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting3-mdx-types | 1 | 7 | 7 | 6504 | 47936 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting4-mdx-types | 1 | 7 | 7 | 6504 | 11084 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-setting5-mdx-types | 1 | 7 | 7 | 6504 | 47936 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| connect-net8-setting6-mdx-types | 1 | 7 | 7 | 6504 | 11088 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-setting7-mdx-types | 1 | 7 | 7 | 6504 | 11084 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7083 |
| connect-net8-timeout | 1 | 7 | 7 | 5912 | 10976 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7085 |
| connect-net8-uncompressed-long | 1 | 7 | 7 | 5880 | 1467626692 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×201043 | `text/xml` ×7 | 7288 |
| default-net48-cancel-mid | 2 | 11 | 11 | 8540 | 20641692 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×2825 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| default-net48-long | 1 | 7 | 7 | 6028 | 125681200 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17215 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| default-net48-mdx-types | 1 | 7 | 7 | 6644 | 11216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7104 |
| default-net48-open-close | 1 | 6 | 6 | 4760 | 9940 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7104 |
| default-net8-cancel-mid | 2 | 11 | 11 | 8524 | 24007664 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3286 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| default-net8-long | 1 | 7 | 7 | 6016 | 125681200 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17215 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| default-net8-mdx-types | 1 | 7 | 7 | 6640 | 11216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| default-net8-open-close | 1 | 6 | 6 | 4760 | 9940 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7103 |
| integrity-net48-cancel-early | 2 | 11 | 11 | 8540 | 4099552 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×559 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net48-cancel-mid | 2 | 11 | 11 | 8540 | 21509868 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×2944 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net48-cellset | 1 | 7 | 7 | 6700 | 27844 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×3 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-close-halfway | 1 | 7 | 7 | 6028 | 125681200 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17215 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-close-keep | 1 | 5 | 5 | 3792 | 9692 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7104 |
| integrity-net48-dax-fault | 1 | 7 | 7 | 5840 | 10844 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7104 |
| integrity-net48-dax-late-fault | 1 | 7 | 7 | 5916 | 1475948 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-dax-types | 1 | 7 | 7 | 7272 | 12236 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7104 |
| integrity-net48-long | 1 | 7 | 7 | 6028 | 125681200 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17215 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net48-mdx-empty | 1 | 7 | 7 | 5924 | 10684 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7104 |
| integrity-net48-mdx-fault | 1 | 7 | 7 | 5864 | 10324 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7104 |
| integrity-net48-mdx-twice | 1 | 8 | 8 | 8528 | 12492 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7104 |
| integrity-net48-mdx-types | 1 | 7 | 7 | 6644 | 11216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7104 |
| integrity-net48-open-close | 1 | 6 | 6 | 4760 | 9948 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7104 |
| integrity-net48-schema | 1 | 7 | 7 | 5824 | 11920 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7104 |
| integrity-net48-timeout | 1 | 7 | 7 | 6060 | 3401372 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×464 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-cancel-early | 2 | 11 | 11 | 8524 | 5172472 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×706 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net8-cancel-mid | 2 | 11 | 11 | 8524 | 25997796 | `10 00 00 00` ×2, `11 00 00 00` ×9 | `10 00 00 00` ×11, `` ×3558 | `application/xml+xpress` ×9, `text/xml` ×2 | 7288 |
| integrity-net8-cellset | 1 | 7 | 7 | 6700 | 27848 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×3 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-close-halfway | 1 | 7 | 7 | 6016 | 125681200 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17215 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-close-keep | 1 | 5 | 5 | 3792 | 9692 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5 | `application/xml+xpress` ×4, `text/xml` ×1 | 7103 |
| integrity-net8-dax-fault | 1 | 7 | 7 | 5840 | 10844 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-dax-late-fault | 1 | 7 | 7 | 5916 | 1475948 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×200 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-dax-types | 1 | 7 | 7 | 7272 | 12240 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-long | 1 | 7 | 7 | 6016 | 125681200 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×17215 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| integrity-net8-mdx-empty | 1 | 7 | 7 | 5920 | 10684 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-mdx-fault | 1 | 7 | 7 | 5860 | 10324 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-mdx-twice | 1 | 8 | 8 | 8520 | 12492 | `10 00 00 00` ×1, `11 00 00 00` ×7 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 7103 |
| integrity-net8-mdx-types | 1 | 7 | 7 | 6640 | 11216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-open-close | 1 | 6 | 6 | 4760 | 9940 | `10 00 00 00` ×1, `11 00 00 00` ×5 | `10 00 00 00` ×6 | `application/xml+xpress` ×5, `text/xml` ×1 | 7103 |
| integrity-net8-schema | 1 | 7 | 7 | 5824 | 11920 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-setting1-mdx-types | 1 | 7 | 7 | 6640 | 11216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-setting2-mdx-types | 1 | 7 | 7 | 6640 | 48164 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting3-mdx-types | 1 | 7 | 7 | 6640 | 48164 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting4-mdx-types | 1 | 7 | 7 | 6640 | 11216 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-setting5-mdx-types | 1 | 7 | 7 | 6640 | 48164 | `00 00 00 00` ×1, `01 00 00 00` ×6 | `00 00 00 00` ×7, `` ×5 | `text/xml` ×7 | 7288 |
| integrity-net8-setting6-mdx-types | 1 | 7 | 7 | 6640 | 11220 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-setting7-mdx-types | 1 | 7 | 7 | 6640 | 11220 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7 | `application/xml+xpress` ×6, `text/xml` ×1 | 7103 |
| integrity-net8-timeout | 1 | 7 | 7 | 6048 | 3273132 | `10 00 00 00` ×1, `11 00 00 00` ×6 | `10 00 00 00` ×7, `` ×447 | `application/xml+xpress` ×6, `text/xml` ×1 | 7288 |
| scoot-sx-xpress-long | 1 | 5 | 5 | 2568 | 28389864 | `00 00 00 00` ×1, `01 00 00 00` ×2, `19 00 00 00` ×2 | `00 00 00 00` ×3, `18 00 00 00` ×2, `` ×3888 | `application/sx+xpress` ×2, `text/xml` ×3 | 7288 |
| scoot-text-long | 1 | 5 | 5 | 2568 | 1471622644 | `00 00 00 00` ×1, `01 00 00 00` ×4 | `00 00 00 00` ×5, `` ×201591 | `text/xml` ×5 | 7288 |
| scoot-xpress-long | 1 | 5 | 5 | 2568 | 125672668 | `10 00 00 00` ×1, `11 00 00 00` ×4 | `10 00 00 00` ×5, `` ×17215 | `application/xml+xpress` ×4, `text/xml` ×1 | 7288 |
