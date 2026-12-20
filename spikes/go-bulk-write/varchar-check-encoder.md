| sent | path | varchar bytes | varchar reads back as | equals the nvarchar | nvarchar bytes |
|---|---|---|---|---|---|
| `plain ascii` | encoder | 706C61696E206173636969 | `plain ascii` | yes | 70006C00610069006E00200061007300630069006900 |
| `café` | encoder | 636166E9 | `café` | yes | 630061006600E900 |
| `naïve Zoë` | encoder | 6E61EF7665205A6FEB | `naïve Zoë` | yes | 6E006100EF007600650020005A006F00EB00 |
| `price €5` | encoder | 7072696365208035 | `price €5` | yes | 700072006900630065002000AC203500 |
| `Ærøskøbing` | encoder | C672F8736BF862696E67 | `Ærøskøbing` | yes | C6007200F80073006B00F800620069006E006700 |
| `` | encoder |  | `` | yes |  |
| `日本語 text` | encoder | 3F3F3F2074657874 | `??? text` | NO | E5652C679E8A20007400650078007400 |
| `smile 😀 end` | encoder | 736D696C65203F3F20656E64 | `smile ?? end` | NO | 73006D0069006C00650020003DD800DE200065006E006400 |
| NULL | encoder | NULL | `NULL` | both NULL | NULL |
| `plain ascii` | extension | 706C61696E206173636969 | `plain ascii` | yes | 70006C00610069006E00200061007300630069006900 |
| `café` | extension | 636166E9 | `café` | yes | 630061006600E900 |
| `naïve Zoë` | extension | 6E61EF7665205A6FEB | `naïve Zoë` | yes | 6E006100EF007600650020005A006F00EB00 |
| `price €5` | extension | 7072696365208035 | `price €5` | yes | 700072006900630065002000AC203500 |
| `Ærøskøbing` | extension | C672F8736BF862696E67 | `Ærøskøbing` | yes | C6007200F80073006B00F800620069006E006700 |
| `` | extension |  | `` | yes |  |
| `日本語 text` | extension | 3F3F3F2074657874 | `??? text` | NO | E5652C679E8A20007400650078007400 |
| `smile 😀 end` | extension | 736D696C65203F3F20656E64 | `smile ?? end` | NO | 73006D0069006C00650020003DD800DE200065006E006400 |
| NULL | extension | NULL | `NULL` | both NULL | NULL |

rows byte-identical between the encoder and the extension: 9 of 9
