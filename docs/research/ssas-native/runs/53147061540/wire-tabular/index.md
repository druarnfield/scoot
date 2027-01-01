| scenario | connections | messages to the server | to the client | bytes to the server | to the client | OPTIONS sent | OPTIONS received | types received | records to the client, most data in one |
|---|---|---|---|---|---|---|---|---|---|
| a-connect-spaced | 1 | 2 | 1 | 828 | 632 | `18 00 00 00` ×1, `19 00 00 00` ×1 | `18 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-connect | 1 | 4 | 4 | 2544 | 3768 | `18 00 00 00` ×1, `19 00 00 00` ×3, `` ×1 | `18 00 00 00` ×4 | `application/sx+xpress` ×3, `text/xml` ×1 | 2067 |
| a-default-cancel-mid | 2 | 11 | 11 | 8044 | 19271176 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×2638 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| a-default-long | 1 | 9 | 9 | 7328 | 56493112 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×7737 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| a-default-open-close | 1 | 7 | 7 | 5040 | 8216 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2134 |
| a-default | 1 | 9 | 9 | 8520 | 13484 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3767 |
| a-integrity-spaced | 1 | 2 | 1 | 868 | 632 | `18 00 00 00` ×1, `19 00 00 00` ×1 | `18 00 00 00` ×1 | `text/xml` ×1 | 607 |
| a-integrity | 1 | 4 | 4 | 2548 | 3768 | `18 00 00 00` ×1, `19 00 00 00` ×3, `` ×1 | `18 00 00 00` ×4 | `application/sx+xpress` ×3, `text/xml` ×1 | 2067 |
| ado-mdx-types | 1 | 8 | 8 | 6596 | 9532 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2114 |
| b-connect-spaced | 1 | 9 | 9 | 8300 | 13320 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3747 |
| b-connect | 1 | 4 | 4 | 2544 | 3768 | `18 00 00 00` ×1, `19 00 00 00` ×3, `` ×1 | `18 00 00 00` ×4 | `application/sx+xpress` ×3, `text/xml` ×1 | 2067 |
| b-default-cancel-mid | 2 | 11 | 11 | 8044 | 21782108 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×2982 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| b-default-long | 1 | 9 | 9 | 7328 | 56493112 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×7737 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| b-default-open-close | 1 | 7 | 7 | 5040 | 8208 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2134 |
| b-default | 1 | 9 | 9 | 8520 | 13484 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3767 |
| b-integrity-spaced | 1 | 9 | 9 | 8520 | 13484 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3767 |
| b-integrity | 1 | 4 | 4 | 2548 | 3768 | `18 00 00 00` ×1, `19 00 00 00` ×3, `` ×1 | `18 00 00 00` ×4 | `application/sx+xpress` ×3, `text/xml` ×1 | 2067 |
| connect-net48-cancel-early | 2 | 11 | 11 | 7764 | 9888 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×4 | 2114 |
| connect-net48-cancel-mid | 2 | 11 | 11 | 7764 | 23044480 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×3155 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| connect-net48-close-halfway | 1 | 9 | 9 | 7108 | 56337940 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×7715 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| connect-net48-dax-fault | 1 | 8 | 8 | 5784 | 9540 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2114 |
| connect-net48-dax-late-fault | 1 | 8 | 8 | 5860 | 1144704 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8, `` ×155 | `application/sx+xpress` ×7, `text/xml` ×1 | 7288 |
| connect-net48-dax-types | 1 | 8 | 8 | 7176 | 10528 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2397 |
| connect-net48-long | 1 | 9 | 9 | 7108 | 56337944 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×7715 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| connect-net48-mdx-empty | 1 | 9 | 9 | 6884 | 12384 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3196 |
| connect-net48-mdx-fault | 1 | 8 | 8 | 5808 | 8636 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2114 |
| connect-net48-mdx-twice | 1 | 11 | 11 | 11740 | 18552 | `18 00 00 00` ×1, `19 00 00 00` ×10, `` ×2 | `18 00 00 00` ×11 | `application/sx+xpress` ×10, `text/xml` ×1 | 3747 |
| connect-net48-mdx-types | 1 | 9 | 9 | 8300 | 13316 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3747 |
| connect-net48-open-close | 1 | 7 | 7 | 4860 | 8088 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2114 |
| connect-net48-schema | 1 | 9 | 9 | 6580 | 27532 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×1 | `application/sx+xpress` ×8, `text/xml` ×1 | 7260 |
| connect-net48-timeout | 1 | 8 | 8 | 5968 | 10498536 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8, `` ×1437 | `application/sx+xpress` ×7, `text/xml` ×1 | 7288 |
| connect-net8-cancel-mid | 2 | 11 | 11 | 7764 | 21012960 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×2877 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| connect-net8-dax-types | 1 | 8 | 8 | 7176 | 10532 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2397 |
| connect-net8-long | 1 | 9 | 9 | 7108 | 56337944 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×7715 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| connect-net8-mdx-twice | 1 | 11 | 11 | 11740 | 18552 | `18 00 00 00` ×1, `19 00 00 00` ×10, `` ×2 | `18 00 00 00` ×11 | `application/sx+xpress` ×10, `text/xml` ×1 | 3747 |
| connect-net8-mdx-types | 1 | 9 | 9 | 8300 | 13324 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3747 |
| connect-net8-open-close | 1 | 7 | 7 | 4860 | 8088 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2114 |
| format-binary-compression-compressed-mdx-types | 1 | 9 | 9 | 8300 | 13316 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3747 |
| format-binary-compression-none-long | 1 | 9 | 9 | 7108 | 238441804 | `08 00 00 00` ×1, `09 00 00 00` ×8, `` ×2 | `08 00 00 00` ×9, `` ×32662 | `application/sx` ×8, `text/xml` ×1 | 7288 |
| format-binary-compression-none-mdx-types | 1 | 9 | 9 | 8300 | 42756 | `08 00 00 00` ×1, `09 00 00 00` ×8, `` ×2 | `08 00 00 00` ×9, `` ×4 | `application/sx` ×8, `text/xml` ×1 | 7268 |
| format-binary-compression-unset-mdx-types | 1 | 9 | 9 | 8300 | 13324 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3747 |
| format-unset-compression-compressed-mdx-types | 1 | 9 | 9 | 8300 | 13316 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3747 |
| format-unset-compression-none-mdx-types | 1 | 9 | 9 | 8300 | 42756 | `08 00 00 00` ×1, `09 00 00 00` ×8, `` ×2 | `08 00 00 00` ×9, `` ×4 | `application/sx` ×8, `text/xml` ×1 | 7268 |
| format-unset-compression-unset-mdx-types | 1 | 9 | 9 | 8300 | 13320 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3747 |
| format-xml-compression-compressed-mdx-types | 1 | 9 | 9 | 8300 | 10380 | `10 00 00 00` ×1, `11 00 00 00` ×8, `` ×2 | `10 00 00 00` ×9, `` ×1 | `application/xml+xpress` ×8, `text/xml` ×1 | 1927 |
| format-xml-compression-none-mdx-types | 1 | 9 | 9 | 8300 | 33832 | `00 00 00 00` ×1, `01 00 00 00` ×8, `` ×2 | `00 00 00 00` ×9, `` ×2 | `text/xml` ×9 | 7288 |
| format-xml-compression-unset-mdx-types | 1 | 9 | 9 | 8300 | 10380 | `10 00 00 00` ×1, `11 00 00 00` ×8, `` ×2 | `10 00 00 00` ×9, `` ×1 | `application/xml+xpress` ×8, `text/xml` ×1 | 1927 |
| integrity-net48-cancel-early | 2 | 11 | 11 | 8044 | 10076 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×4 | 2134 |
| integrity-net48-cancel-mid | 2 | 11 | 11 | 8044 | 19315352 | `00 00 00 00` ×1, `01 00 00 00` ×2, `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×3 | `00 00 00 00` ×3, `18 00 00 00` ×8, `` ×2644 | `application/sx+xpress` ×7, `text/xml` ×4 | 7288 |
| integrity-net48-close-halfway | 1 | 9 | 9 | 7328 | 56493112 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×7737 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| integrity-net48-dax-fault | 1 | 8 | 8 | 5984 | 9684 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2134 |
| integrity-net48-dax-late-fault | 1 | 8 | 8 | 6060 | 1147980 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8, `` ×156 | `application/sx+xpress` ×7, `text/xml` ×1 | 7288 |
| integrity-net48-dax-types | 1 | 8 | 8 | 7376 | 10668 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2417 |
| integrity-net48-long | 1 | 9 | 9 | 7328 | 56493112 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×7737 | `application/sx+xpress` ×8, `text/xml` ×1 | 7288 |
| integrity-net48-mdx-empty | 1 | 9 | 9 | 7104 | 12548 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3216 |
| integrity-net48-mdx-fault | 1 | 8 | 8 | 6008 | 8784 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2134 |
| integrity-net48-mdx-twice | 1 | 11 | 11 | 12000 | 18756 | `18 00 00 00` ×1, `19 00 00 00` ×10, `` ×2 | `18 00 00 00` ×11 | `application/sx+xpress` ×10, `text/xml` ×1 | 3767 |
| integrity-net48-mdx-types | 1 | 9 | 9 | 8520 | 13476 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9 | `application/sx+xpress` ×8, `text/xml` ×1 | 3767 |
| integrity-net48-open-close | 1 | 7 | 7 | 5040 | 8212 | `18 00 00 00` ×1, `19 00 00 00` ×6, `` ×2 | `18 00 00 00` ×7 | `application/sx+xpress` ×6, `text/xml` ×1 | 2134 |
| integrity-net48-schema | 1 | 9 | 9 | 6800 | 27712 | `18 00 00 00` ×1, `19 00 00 00` ×8, `` ×2 | `18 00 00 00` ×9, `` ×1 | `application/sx+xpress` ×8, `text/xml` ×1 | 7260 |
| integrity-net48-timeout | 1 | 8 | 8 | 6168 | 10633488 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8, `` ×1455 | `application/sx+xpress` ×7, `text/xml` ×1 | 7288 |
| values-msolap | 63 | 540 | 540 | 409372 | 1881748 | `18 00 00 00` ×63, `19 00 00 00` ×477, `` ×126 | `18 00 00 00` ×540, `` ×161 | `application/sx+xpress` ×477, `text/xml` ×63 | 7288 |
