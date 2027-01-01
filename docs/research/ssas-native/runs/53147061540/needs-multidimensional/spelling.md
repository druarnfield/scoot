# A cell printed from its binary value, beside the server's own text (multidimensional)

Every cell of the type statements, of a DAX statement of 300,000 rows made to hold many different doubles, currencies and dates, and of large MDX results with derived measures. The server's text is what the text reply holds; scoot's is printed from the value the binary reply holds.

| kind of cell | cells | spelled the same | spelled otherwise | of those, doubles whose server text reads back to the same bits |
|---|---|---|---|---|
| bool in a column of no declared type | 3 | 3 | 0 | 0 |
| bool in a column of xsd:boolean | 302163 | 302163 | 0 | 0 |
| decimal in a column of no declared type | 2025281 | 2025281 | 0 | 0 |
| decimal in a column of xsd:decimal | 300016 | 300016 | 0 | 0 |
| float in a column of no declared type | 8068820 | 7509485 | 559335 | 559335 |
| float in a column of xsd:double | 1800021 | 1664601 | 135420 | 135420 |
| float, a 4-byte real by its nine digits in a column of no declared type | 2453 | 2453 | 0 | 0 |
| int in a column of no declared type | 4023773 | 4023773 | 0 | 0 |
| int in a column of xsd:long | 600014 | 600014 | 0 | 0 |
| int in a column of xsd:unsignedInt | 4255 | 4255 | 0 | 0 |
| int in a column of xsd:unsignedShort | 2149 | 2149 | 0 | 0 |
| string in a column of no declared type | 3 | 3 | 0 | 0 |
| string in a column of xsd:string | 4074499 | 4074499 | 0 | 0 |
| time in a column of no declared type | 5 | 5 | 0 | 0 |
| time in a column of xsd:dateTime | 300028 | 300028 | 0 | 0 |

## Examples of each kind spelled otherwise

**float in a column of no declared type**

- the server `3.1929268633122747E3`, scoot `3.1929268633122746E3`; the server's text reads back to the same bits (mdx-measures)
- the server `5.592098518165774E-1`, scoot `5.592098518165775E-1`; the server's text reads back to the same bits (mdx-measures)
- the server `2.2665866666666666E3`, scoot `2.2665866666666665E3`; the server's text reads back to the same bits (mdx-many)
- the server `6.653666666666667E1`, scoot `6.653666666666668E1`; the server's text reads back to the same bits (mdx-many)
- the server `2.1332033333333334E3`, scoot `2.1332033333333333E3`; the server's text reads back to the same bits (mdx-many)
- the server `5.691938461538461E2`, scoot `5.691938461538462E2`; the server's text reads back to the same bits (mdx-many)
- the server `2.8666566666666663E3`, scoot `2.8666566666666662E3`; the server's text reads back to the same bits (mdx-many)
- the server `1.2285671428571427E3`, scoot `1.2285671428571426E3`; the server's text reads back to the same bits (mdx-many)
- the server `2.6645666666666665E2`, scoot `2.6645666666666664E2`; the server's text reads back to the same bits (mdx-many)
- the server `4.5704857142857145E2`, scoot `4.5704857142857144E2`; the server's text reads back to the same bits (mdx-many)
- the server `1.5999799999999998E3`, scoot `1.5999799999999997E3`; the server's text reads back to the same bits (mdx-many)
- the server `1.4284428571428572E2`, scoot `1.4284428571428571E2`; the server's text reads back to the same bits (mdx-many)

**float in a column of xsd:double**

- the server `1.4285714285714285E-1`, scoot `1.4285714285714284E-1`; the server's text reads back to the same bits (dax-many)
- the server `1.7320508075688772`, scoot `1.7320508075688771`; the server's text reads back to the same bits (dax-many)
- the server `-2.3333333333333335`, scoot `-2.3333333333333334`; the server's text reads back to the same bits (dax-many)
- the server `1.1428571428571428`, scoot `1.1428571428571427`; the server's text reads back to the same bits (dax-many)
- the server `2.8284271247461903`, scoot `2.8284271247461902`; the server's text reads back to the same bits (dax-many)
- the server `-3.3333333333333335`, scoot `-3.3333333333333334`; the server's text reads back to the same bits (dax-many)
- the server `1.5714285714285714`, scoot `1.5714285714285713`; the server's text reads back to the same bits (dax-many)
- the server `1.7142857142857142`, scoot `1.7142857142857141`; the server's text reads back to the same bits (dax-many)
- the server `3.4641016151377544`, scoot `3.4641016151377543`; the server's text reads back to the same bits (dax-many)
- the server `2.2857142857142856`, scoot `2.2857142857142855`; the server's text reads back to the same bits (dax-many)
- the server `2.4285714285714284`, scoot `2.4285714285714283`; the server's text reads back to the same bits (dax-many)
- the server `3.2857142857142856`, scoot `3.2857142857142855`; the server's text reads back to the same bits (dax-many)

## Statements not compared to their end

- dax-late-fault: the text reply failed at row 299998: xmla: the server failed the statement: 0xC13A0162 Query (1, 77) late
- dax-alone-s_long: the text reply failed at row 0: xmla: the server failed the statement: 0xC1030004 Memory error: While attempting to store a string, a string was found that was larger than the page size selected. The operation cannot be completed.
- dax-alone-s_ctl: the text reply failed at row 0: xmla: the server failed the statement: 0xC13A015D Query (1, 29) Function 'UNICHAR' does not return invalid XML characters.
- dax-alone-s_fffe: the text reply failed at row 0: xmla: the server failed the statement: 0xC13A015E Query (1, 30) The code point does not correspond to a valid character.
- mdx-alone-p_ctl: the text reply failed at row 0: xmla: row 1, column "[Measures].[p_ctl]": the text holds a character or a "]]>" that XML does not allow
