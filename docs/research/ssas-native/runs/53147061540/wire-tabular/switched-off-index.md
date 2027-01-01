| scenario | connections | messages to the server | to the client | bytes to the server | to the client | OPTIONS sent | OPTIONS received | types received | records to the client, most data in one |
|---|---|---|---|---|---|---|---|---|---|
| off-1-msolap | 1 | 8 | 8 | 7376 | 10672 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2417 |
| off-2-msolap | 1 | 8 | 8 | 7376 | 8104 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `10 00 00 00` ×8 | `application/xml+xpress` ×7, `text/xml` ×1 | 2254 |
| off-3-msolap | 1 | 8 | 8 | 7376 | 33084 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `08 00 00 00` ×8, `` ×3 | `application/sx` ×7, `text/xml` ×1 | 7268 |
| off-4-msolap | 1 | 8 | 8 | 7376 | 24728 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `00 00 00 00` ×8, `` ×1 | `text/xml` ×8 | 7276 |
| off-5-msolap | 1 | 8 | 8 | 7376 | 10672 | `18 00 00 00` ×1, `19 00 00 00` ×7, `` ×2 | `18 00 00 00` ×8 | `application/sx+xpress` ×7, `text/xml` ×1 | 2417 |
