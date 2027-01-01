# A cell printed from its binary value, beside the server's own text (tabular)

Every cell of the type statements, of a DAX statement of 300,000 rows made to hold many different doubles, currencies and dates, and of large MDX results with derived measures. The server's text is what the text reply holds; scoot's is printed from the value the binary reply holds.

| kind of cell | cells | spelled the same | spelled otherwise | of those, doubles whose server text reads back to the same bits |
|---|---|---|---|---|
| bool in a column of no declared type | 3 | 3 | 0 | 0 |
| bool in a column of xsd:boolean | 301373 | 301373 | 0 | 0 |
| decimal in a column of no declared type | 1000009 | 1000009 | 0 | 0 |
| decimal in a column of xsd:decimal | 300018 | 300018 | 0 | 0 |
| float in a column of no declared type | 3995720 | 3734840 | 260880 | 260880 |
| float in a column of xsd:double | 1800023 | 1664603 | 135420 | 135420 |
| float, a 4-byte real by its nine digits in a column of no declared type | 4296 | 4296 | 0 | 0 |
| int in a column of no declared type | 2000092 | 2000092 | 0 | 0 |
| int in a column of xsd:long | 600017 | 600017 | 0 | 0 |
| int in a column of xsd:unsignedInt | 1409 | 1409 | 0 | 0 |
| int in a column of xsd:unsignedShort | 1367 | 1367 | 0 | 0 |
| string in a column of no declared type | 2 | 2 | 0 | 0 |
| string in a column of xsd:string | 2005748 | 2005748 | 0 | 0 |
| time in a column of no declared type | 5 | 5 | 0 | 0 |
| time in a column of xsd:dateTime | 300020 | 300020 | 0 | 0 |

## Examples of each kind spelled otherwise

**float in a column of no declared type**

- the server `2.6558142857142857E3`, scoot `2.6558142857142856E3`; the server's text reads back to the same bits (mdx-many)
- the server `8.263566666666667E3`, scoot `8.263566666666668E3`; the server's text reads back to the same bits (mdx-many)
- the server `3.9843857142857146E3`, scoot `3.9843857142857145E3`; the server's text reads back to the same bits (mdx-many)
- the server `1.9301833333333334E3`, scoot `1.9301833333333333E3`; the server's text reads back to the same bits (mdx-many)
- the server `9.943391891891892E2`, scoot `9.943391891891893E2`; the server's text reads back to the same bits (mdx-many)
- the server `1.9964444444444442E2`, scoot `1.9964444444444441E2`; the server's text reads back to the same bits (mdx-many)
- the server `1.2129142857142856E3`, scoot `1.2129142857142855E3`; the server's text reads back to the same bits (mdx-many)
- the server `3.8634666666666667E3`, scoot `3.8634666666666666E3`; the server's text reads back to the same bits (mdx-many)
- the server `1.6557714285714285E3`, scoot `1.6557714285714284E3`; the server's text reads back to the same bits (mdx-many)
- the server `2.0986285714285714E3`, scoot `2.0986285714285713E3`; the server's text reads back to the same bits (mdx-many)
- the server `2.5414857142857145E3`, scoot `2.5414857142857144E3`; the server's text reads back to the same bits (mdx-many)
- the server `3.4272000000000003E3`, scoot `3.4272000000000002E3`; the server's text reads back to the same bits (mdx-many)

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
- dax-alone-s_ctl: the text reply failed at row 0: xmla: the server failed the statement: 0xC13A015D Query (1, 29) Function 'UNICHAR' does not return invalid XML characters.
- dax-alone-s_fffe: the text reply failed at row 0: xmla: the server failed the statement: 0xC13A015E Query (1, 30) The code point does not correspond to a valid character.
- mdx-alone-p_err: the text reply failed at row 0: xmla: the server failed the statement: 0xC1010000 The following system error occurred:  Type mismatch. ; 0xC10A00BC Query (1, 35) There is a Type mismatch for the Divide operator.
- mdx-alone-p_ctl: the text reply failed at row 0: xmla: row 1, column "[Measures].[p_ctl]": the text holds a character or a "]]>" that XML does not allow
