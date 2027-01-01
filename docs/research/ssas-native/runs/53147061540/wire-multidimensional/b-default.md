# b-default

the native provider on net48; scenario reader; database awmd; setting ''; statement mdx-types.statement; more ; exit code 0; server's CPU until a second after the client ended 0.45 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.060 opened: server 16.0.42.209 through MSOLAP
0.564 ExecuteReader returned, 12 columns
0.568 1 rows read
0.573 closed
```

## conn-1: 8536 bytes to the server in 9 messages, 34780 bytes to the client in 9 messages

### 1. client to server, at 0.000 s (to 0.000 s)

- TYPE `text/xml`; 1 records, data of 414 to 414 bytes, 414 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- text XML, 414 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>(a token of 182 characters, left out)</SspiHandshake></Authenticate></soap:Body></soap:Envelope>
```

### 2. server to client, at 0.001 s (to 0.001 s)

- TYPE `text/xml`; 1 records, data of 607 to 607 bytes, 607 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- text XML, 607 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>(a token of 342 characters, left out)</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 3. client to server, at 0.004 s (to 0.004 s)

- TYPE `text/xml`; 1 records, data of 402 to 402 bytes, 402 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 402 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>(a token of 170 characters, left out)</SspiHandshake></Authenticate></soap:Body></soap:Envelope>
```

### 4. server to client, at 0.004 s (to 0.004 s)

- TYPE `application/sx+xpress`; 1 records, data of 385 to 385 bytes, 385 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 385 bytes to 652
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 10, qname definitions 7 (the first at byte 146, the last at byte 616 of 652); flushes 0; extensions []; tokens: SQL-BINARY 1, SQL-NCHAR 2, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 10, ENDATTRIBUTES-TOKEN 2, ATTRIBUTE-TOKEN 2, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns:="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>(a token of 110 characters, left out)</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.006 s (to 0.006 s)

- TYPE `text/xml`; 1 records, data of 684 to 684 bytes, 684 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 664 bytes of data, 16 bytes of tokens
- not readable as its type says: 664 bytes, the first: 36 08 19 02 49 61 98 01 22 e9 fb 53 db b5 1a 46 1b ff ff 2c 9f fd 83 77 d1 0e 7a 27 f5 fd 2d 7b d8 51 8f a8 7e 6a 18 e2 8e d1 35 57 3f 4a 0a 1b 88 c9 d5 5b 9e 4f 7c 59 59 cd 4c a0 fb 72 57 3a
- printable runs in it: ">PINBwz)"

### 6. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3676247824 bytes, 2449684952 compressed, is larger than is read; the first bytes: 10 17 1f db d8 39 03 92 0d 37 c1 61 97 d5 86 fe 41 d2 27 82 0f 52 14 bb 65 79 5c ba 93 4d c6 86 1b 26 ee fd 40 db c0 52 97 55 b0 6b 6f 13 be 19

### 7. client to server, at 0.009 s (to 0.009 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- not readable as its type says: 845 bytes, the first: 4d 36 df 47 20 e5 33 0f b8 1e 0d 12 b2 fd f9 2a fe 29 ea e1 57 91 ef 41 64 22 f6 8e 9c 9a 98 26 cc 2d 92 62 c6 99 09 1f 06 24 a4 0a 6a 18 fc db 30 51 fe e1 db 32 eb d9 1e e1 55 6c 4d 35 b1 49
- printable runs in it: " paH.p@"

### 8. server to client, at 0.009 s (to 0.009 s)

- TYPE `application/sx+xpress`; 1 records, data of 472 to 472 bytes, 472 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 452 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3500345271 bytes, 2571951453 compressed, is larger than is read; the first bytes: b7 07 a3 d0 5d dd 4c 99 eb ea e9 d0 82 21 c1 ae 87 fd 53 6b 6f 5a 13 d2 4c 25 5e 7b 50 1b bf ed 4e ba 8e 2a c1 e6 8e f4 07 12 6b 84 c3 d2 ed f8

### 9. client to server, at 0.009 s (to 0.009 s)

- TYPE `text/xml`; 1 records, data of 907 to 907 bytes, 907 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 887 bytes of data, 16 bytes of tokens
- not readable as its type says: 887 bytes, the first: 3b 81 ea 37 07 15 dd 88 16 87 b9 ac ef dd 18 62 f0 00 67 39 3d e4 8c 71 7a 2c 9b b0 72 f8 3a 93 45 14 27 d4 a4 3d 5e 0a d9 8c 99 fa 60 64 2c 4c 20 58 28 0b c5 c4 5b 4f 4e 3d e7 9f 46 0f 19 b2
- printable runs in it: "`d,L X("

### 10. server to client, at 0.011 s (to 0.011 s)

- TYPE `application/sx+xpress`; 1 records, data of 1916 to 1916 bytes, 1916 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1896 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 1213389166 bytes, 2152407454 compressed, is larger than is read; the first bytes: 6e d9 52 48 9e 21 4b 80 fe 23 b3 1e 25 8f 5d ee ee 32 72 e0 9d 7c e8 d6 cb 53 53 cd 44 89 b1 bf b3 72 c0 31 96 84 5f f2 7d 34 e5 c6 1c a0 6e b4

### 11. client to server, at 0.011 s (to 0.011 s)

- TYPE `text/xml`; 1 records, data of 1097 to 1097 bytes, 1097 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1077 bytes of data, 16 bytes of tokens
- not readable as its type says: 1077 bytes, the first: 63 13 a5 de bd 79 ee c9 cc 10 2e 04 ae 76 ac 54 5c a5 dd 79 a0 83 cb f0 bb 01 a4 22 6b 7a 19 71 95 a8 10 f2 99 61 6b 8d 59 8e 09 d8 ab ef 0b 4b f4 78 46 52 45 d4 27 0c 15 03 6a 57 b7 bb 71 cf
- printable runs in it: "TM^)61" "4X8uL "

### 12. server to client, at 0.011 s (to 0.011 s)

- TYPE `application/sx+xpress`; 1 records, data of 2146 to 2146 bytes, 2146 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2126 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 71583363 bytes, 3883732822 compressed, is larger than is read; the first bytes: 83 46 44 04 56 0f 7d e7 df 75 a3 94 c4 90 fb bb 86 9c aa 9b 29 79 8d 43 b8 7e 94 b8 2f 84 ad 15 8e 52 cf 66 fc a5 e0 76 38 c7 6c 34 08 d6 cc 03

### 13. client to server, at 0.027 s (to 0.027 s)

- TYPE `text/xml`; 1 records, data of 1708 to 1708 bytes, 1708 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1688 bytes of data, 16 bytes of tokens
- not readable as its type says: 1688 bytes, the first: 02 c5 cf da 32 c7 6f 34 df 61 d5 a8 6b 71 bd 88 a7 71 eb 2e f6 8a 93 26 ff a6 5f 53 77 fd bc 0f 0f 43 ff c3 56 a6 cc 64 c0 5f 7a f4 b6 53 2d 8c 02 5d 52 06 6e 29 ac 48 4e 3d c2 99 e8 98 12 da
- printable runs in it: "Zt 59(" "|t-%|h" "z+-;q0"

### 14. server to client, at 0.519 s (to 0.524 s)

- TYPE `application/sx+xpress`; 4 records, data of 3182 to 7288 bytes, 25018 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×3
- framed: 4 frames, 24938 bytes of data, 64 bytes of tokens
- does not decompress: xmla: a compression block of 754314825 bytes, 48015893 compressed, is larger than is read; the first bytes: 49 ee f5 2c 15 aa dc 02 7a 8f a2 67 c3 36 4a 23 70 a4 b4 42 e5 a3 28 09 e9 e2 a9 11 c7 ba 70 4c 12 26 6b 6a cb 82 e3 25 1c 9e 36 57 64 86 53 77

### 15. client to server, at 0.525 s (to 0.525 s)

- TYPE `text/xml`; 1 records, data of 1738 to 1738 bytes, 1738 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1718 bytes of data, 16 bytes of tokens
- not readable as its type says: 1718 bytes, the first: 55 95 6a 16 3d ea a9 5a 68 ac 85 32 d8 f3 26 0f 42 6e 16 2f 7e af d6 21 a8 11 2d 86 05 70 38 cd b8 14 e1 37 1a 8c 81 64 c8 f9 a0 69 de 38 60 5f b5 be 5c 6c 8a 62 0a ad e6 e8 3f c6 e5 32 f8 36
- printable runs in it: "GSxsv "

### 16. server to client, at 0.529 s (to 0.529 s)

- TYPE `application/sx+xpress`; 1 records, data of 1424 to 1424 bytes, 1424 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1404 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2603775588 bytes, 1846281703 compressed, is larger than is read; the first bytes: 64 76 32 9b e7 05 0c 6e 00 a5 03 85 5e df 8a e9 b4 27 09 e3 8e a4 97 19 29 23 42 30 fd 87 cd a0 a4 16 05 32 0a 1d 04 4b e8 9d 4b c6 79 0d b3 a6

### 17. client to server, at 0.540 s (to 0.540 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- not readable as its type says: 402 bytes, the first: 31 ad a9 70 0e 1d 3e 37 82 55 bc 25 89 39 b0 91 1e d3 95 90 83 dd 82 90 c7 82 2e cd a5 86 0b 19 d4 31 97 bf bd c2 22 0a 85 e1 30 d6 b0 d5 bb 11 a3 09 35 5b 65 33 66 f9 49 a7 8f 69 dd 3f aa 38
- printable runs in it: "&vN~Tj" "ppRN{f"

### 18. server to client, at 0.540 s (to 0.540 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 196532235 bytes, 1339088700 compressed, is larger than is read; the first bytes: 0b d8 b6 0b 3c df d0 4f 40 00 07 ee ec 83 76 3e a6 0f e5 8a 76 de e9 03 37 e3 19 bc 98 ff 62 b6 e7 2b e4 21 49 b7 ec ea 3f 02 f2 99 6d 24 1d ec
