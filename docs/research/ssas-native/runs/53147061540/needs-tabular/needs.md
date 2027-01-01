# What the production reader needs, each tried (tabular)

## One statement as text and the next as binary, in one session

One connection, the OPTIONS byte changed before each statement. Every statement is `EVALUATE ROW("a", 1, "b", "x", "c", 0.5)`.

| statement | asked | the reply's TYPE | the server's OPTIONS byte | rows | the cells |
|---|---|---|---|---|---|
| 1 | nothing (`0x00`) | `text/xml` | `0x00` | 1 | int `1`; string `x` 1 UTF-16 units: 0078; float `0.5` 3fe0000000000000;  |
| 2 | both (`0x18`) | `application/sx+xpress` | `0x18` | 1 | the same as the first |
| 3 | compression (`0x10`) | `application/xml+xpress` | `0x10` | 1 | the same as the first |
| 4 | binary (`0x08`) | `application/sx` | `0x08` | 1 | the same as the first |
| 5 | nothing (`0x00`) | `text/xml` | `0x00` | 1 | the same as the first |
| 6 | both (`0x18`) | `application/sx+xpress` | `0x18` | 1 | the same as the first |
| 7 | binary (`0x08`) | `application/sx` | `0x08` | 1 | the same as the first |
| 8 | compression (`0x10`) | `application/xml+xpress` | `0x10` | 1 | the same as the first |
| 9 | nothing (`0x00`) | `text/xml` | `0x00` | 1 | the same as the first |
| 10 | both (`0x18`) | `application/sx+xpress` | `0x18` | 1 | the same as the first |

## Asking from the first record, as the native provider does

The provider sets its bits on its first record and reads its second login reply, and the session's, as binary XML. scoot here does the same: those replies are turned to the text they stand for and read by the login as it is.

| asked from the first record | opened | every message received, by what it answered and its TYPE | the statement's cells |
|---|---|---|---|
| both (`0x18`) | yes | before: other application/sx+xpress: 1, other text/xml: 3, statement application/sx+xpress: 3, statement application/sx: 2, statement application/xml+xpress: 2, statement text/xml: 3. after: other application/sx+xpress: 4, other text/xml: 4, statement application/sx+xpress: 4, statement application/sx: 2, statement application/xml+xpress: 2, statement text/xml: 3 | the same as the first |
| binary (`0x08`) | yes | before: other application/sx+xpress: 4, other text/xml: 4, statement application/sx+xpress: 4, statement application/sx: 2, statement application/xml+xpress: 2, statement text/xml: 3. after: other application/sx+xpress: 4, other application/sx: 3, other text/xml: 5, statement application/sx+xpress: 4, statement application/sx: 3, statement application/xml+xpress: 2, statement text/xml: 3 | the same as the first |
| compression (`0x10`) | yes | before: other application/sx+xpress: 4, other application/sx: 3, other text/xml: 5, statement application/sx+xpress: 4, statement application/sx: 3, statement application/xml+xpress: 2, statement text/xml: 3. after: other application/sx+xpress: 4, other application/sx: 3, other application/xml+xpress: 3, other text/xml: 6, statement application/sx+xpress: 4, statement application/sx: 3, statement application/xml+xpress: 3, statement text/xml: 3 | the same as the first |

## Faults, as each reader names them

| statement | asked | rows read before it | the error | the next statement on the same connection |
|---|---|---|---|---|
| dax-fault | nothing (`0x00`) | 0 | kind statement, code `0xC10E0002`, transient false: xmla: the server refused the statement: 0xC10E0002 Query (1, 22) The syntax for ')' is incorrect. (EVALUATE ROW("x", 1 +)). | read |
| dax-fault | compression (`0x10`) | 0 | kind statement, code `0xC10E0002`, transient false: xmla: the server refused the statement: 0xC10E0002 Query (1, 22) The syntax for ')' is incorrect. (EVALUATE ROW("x", 1 +)). | read |
| dax-fault | both (`0x18`) | 0 | kind statement, code `0xC10E0002`, transient false: xmla: the server refused the statement: 0xC10E0002 Query (1, 22) The syntax for ')' is incorrect. (EVALUATE ROW("x", 1 +)). | read |
| mdx-fault | nothing (`0x00`) | 0 | kind statement, code `0xC10E0001`, transient false: xmla: the server refused the statement: 0xC10E0001 The end of the input was reached. | read |
| mdx-fault | compression (`0x10`) | 0 | kind statement, code `0xC10E0001`, transient false: xmla: the server refused the statement: 0xC10E0001 The end of the input was reached. | read |
| mdx-fault | both (`0x18`) | 0 | kind statement, code `0xC10E0001`, transient false: xmla: the server refused the statement: 0xC10E0001 The end of the input was reached. | read |
| dax-late-fault | nothing (`0x00`) | 299998 | kind statement, code `0xC13A0162`, transient false: xmla: the server failed the statement: 0xC13A0162 Query (1, 77) late | read |
| dax-late-fault | compression (`0x10`) | 299998 | kind statement, code `0xC13A0162`, transient false: xmla: the server failed the statement: 0xC13A0162 Query (1, 77) late | read |
| dax-late-fault | both (`0x18`) | 299998 | kind statement, code `0xC13A0162`, transient false: xmla: the server failed the statement: 0xC13A0162 Query (1, 77) late | read |
| mdx-alone-p_err | nothing (`0x00`) | 0 | kind statement, code `0xC1010000`, transient false: xmla: the server failed the statement: 0xC1010000 The following system error occurred:  Type mismatch. ; 0xC10A00BC Query (1, 35) There is a Type mismatch for the Divide operator. | read |
| mdx-alone-p_err | compression (`0x10`) | 0 | kind statement, code `0xC1010000`, transient false: xmla: the server failed the statement: 0xC1010000 The following system error occurred:  Type mismatch. ; 0xC10A00BC Query (1, 35) There is a Type mismatch for the Divide operator. | read |
| mdx-alone-p_err | both (`0x18`) | 0 | kind statement, code `0xC1010000`, transient false: xmla: the server failed the statement: 0xC1010000 The following system error occurred:  Type mismatch. ; 0xC10A00BC Query (1, 35) There is a Type mismatch for the Divide operator. | read |

## A read cancelled part-way by closing the socket

The server's CPU over 10 idle seconds before: 0.00 s.

| asked | rows read | the error | errors.Is(context.Canceled) | the server's CPU in the 10 s after | the server's commands while it ran (at row 50,000) | right after the cancel | and 10 s after |
|---|---|---|---|---|---|---|---|
| nothing (`0x00`) | 100004 | xmla: the statement was cancelled: context canceled | true | 0.00 s | 0 of 40 commands carry the marker.  | 0 of 40 commands carry the marker.  | 0 of 39 commands carry the marker.  |
| compression (`0x10`) | 100007 | xmla: the statement was cancelled: context canceled | true | 0.00 s | 0 of 40 commands carry the marker.  | 0 of 40 commands carry the marker.  | 0 of 40 commands carry the marker.  |
| both (`0x18`) | 100040 | xmla: the statement was cancelled: context canceled | true | 0.03 s | 0 of 41 commands carry the marker.  | 0 of 41 commands carry the marker.  | 0 of 41 commands carry the marker.  |

Read whole as compressed binary, for comparison: 1000000 rows in 5.2 s, the server's CPU 5.23 s, read.

## A bound on one value

The text reader bounds a tag at 1 MiB and a value not at all. The binary reader is given a bound on a string's length, checked before the string is read.

- a cell of 16,384 characters with the bound at 1000 UTF-16 units: 0 rows, kind response, code ``, transient false: xmla: a value of 16384 UTF-16 units is longer than the 1000 that are read
- a cell of 16,384 characters with the bound at 16383 UTF-16 units: 0 rows, kind response, code ``, transient false: xmla: a value of 16384 UTF-16 units is longer than the 16383 that are read
- a cell of 16,384 characters with the bound at 16384 UTF-16 units: 1 rows, no error
- a cell of 16,384 characters with the bound at 268435456 UTF-16 units: 1 rows, no error
- the same cell read as text: 1 rows, no error
