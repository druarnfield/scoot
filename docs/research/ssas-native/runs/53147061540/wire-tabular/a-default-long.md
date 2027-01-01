# a-default-long

the native provider on net48; scenario reader; database bench; setting ''; statement 1-grid.mdx; more ; exit code 0; server's CPU until a second after the client ended 11.44 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.043 opened: server 16.0.42.209 through MSOLAP
11.892 ExecuteReader returned, 5 columns
13.634 1000000 rows read
13.651 closed
```

## conn-1: 7328 bytes to the server in 9 messages, 56493112 bytes to the client in 9 messages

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

### 3. client to server, at 0.002 s (to 0.002 s)

- TYPE `text/xml`; 1 records, data of 402 to 402 bytes, 402 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 402 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>(a token of 170 characters, left out)</SspiHandshake></Authenticate></soap:Body></soap:Envelope>
```

### 4. server to client, at 0.003 s (to 0.003 s)

- TYPE `application/sx+xpress`; 1 records, data of 385 to 385 bytes, 385 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 385 bytes to 652
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 10, qname definitions 7 (the first at byte 146, the last at byte 616 of 652); flushes 0; extensions []; tokens: SQL-BINARY 1, SQL-NCHAR 2, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 10, ENDATTRIBUTES-TOKEN 2, ATTRIBUTE-TOKEN 2, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns:="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>(a token of 110 characters, left out)</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.004 s (to 0.004 s)

- TYPE `text/xml`; 1 records, data of 684 to 684 bytes, 684 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 664 bytes of data, 16 bytes of tokens
- not readable as its type says: 664 bytes, the first: 08 dd fb 46 c1 72 76 65 ad 8d c3 7b 1d 9b 6b 2a fd 6b 69 7c 85 33 41 81 0b a7 00 d5 1d 12 42 de 96 e8 b4 61 df 09 b5 be 8f 93 bf 33 8e c6 d9 8e 81 6b ec 87 12 af 2c 38 11 5a c8 66 8c 70 b8 05
- printable runs in it: "+gTPb>" "q! [a,'"

### 6. server to client, at 0.004 s (to 0.004 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2538606716 bytes, 2703625351 compressed, is larger than is read; the first bytes: 7c 10 50 97 87 0c 26 a1 fb c0 9f d0 70 da 0d da ba 7d 2b 07 3a 78 88 ce 62 3c c5 dc 22 6a 4f 4f e5 ef 36 dd fd 02 83 3f 16 50 23 df 23 1d e9 e3

### 7. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- not readable as its type says: 845 bytes, the first: 49 70 a2 18 7e 25 5b 71 ee b9 ee f1 af 63 5e 2c e7 5e 08 29 20 b4 71 99 38 d9 3b f3 74 82 4c dd d0 50 23 15 bc f8 4e 32 13 28 3f 1b de db f8 94 b5 d7 70 b4 1b 94 a5 f1 fd fe 78 19 8b 1b 7c 03
- printable runs in it: "nSa\\(9"

### 8. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 908 to 908 bytes, 908 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 888 bytes of data, 16 bytes of tokens
- not readable as its type says: 888 bytes, the first: 1a 72 41 7d b6 1d 31 05 e4 5e a4 34 a8 7e b3 2f 08 d7 d9 41 87 9e 3c f7 f8 82 45 78 9e 15 68 62 0a 38 40 35 ea c4 3d cb 30 ed 93 60 4c 6b 48 b0 ff e8 76 ec b4 4b 43 20 2c 13 23 00 69 62 8b 68

### 9. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/sx+xpress`; 1 records, data of 473 to 473 bytes, 473 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 453 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3613654374 bytes, 917218912 compressed, is larger than is read; the first bytes: 66 fd 63 d7 60 a6 ab 36 46 b9 24 d9 f2 07 00 29 48 9f e4 f7 d9 56 5a d2 e3 b0 40 f7 e9 8f 0e 7a 2e c5 19 6a d5 e9 a7 75 4c 92 34 fc 94 a1 d3 13

### 10. client to server, at 0.006 s (to 0.006 s)

- TYPE `text/xml`; 1 records, data of 1098 to 1098 bytes, 1098 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1078 bytes of data, 16 bytes of tokens
- not readable as its type says: 1078 bytes, the first: 32 30 21 ca 49 77 e6 0f 31 ad d7 00 37 b2 53 ef 14 55 8a b3 85 11 ca 0b a1 81 42 b4 c8 b0 f9 0a 20 fc a8 cf 38 97 45 1e a7 52 3f 70 6c 91 06 82 36 70 a6 42 ab 44 fb 88 5f 62 e0 a3 87 fb 0e bd
- printable runs in it: "V-,dw_" "|VW5rM" "wIY;HzK" "Py+CUS="

### 11. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 1917 to 1917 bytes, 1917 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1897 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2926694970 bytes, 3578121679 compressed, is larger than is read; the first bytes: 3a d2 71 ae cf cd 45 d5 a4 82 6c 64 f8 86 32 9a 88 90 01 19 24 52 4e 2c e5 c5 50 26 d6 5b 09 80 52 0b fa 84 ea 9c 8c 93 d9 c3 eb ac 2a 3e 1c 74

### 12. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 2134 to 2134 bytes, 2134 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2114 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3527113224 bytes, 287342231 compressed, is larger than is read; the first bytes: 08 7a 3b d2 97 7e 20 11 1b 41 45 c4 1e f8 d7 00 ef 97 f3 5f a8 a1 3e e7 01 ac 05 dc 99 8d 87 82 dd 64 16 8d 94 2e 4a 1a 9d e5 46 be cd ce 0f 77

### 13. client to server, at 0.014 s (to 0.014 s)

- TYPE `text/xml`; 1 records, data of 1104 to 1104 bytes, 1104 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1084 bytes of data, 16 bytes of tokens
- not readable as its type says: 1084 bytes, the first: ee 45 92 82 b8 ab b7 9b 22 d1 69 b8 23 5d cb d6 33 3b ae da d3 cf b3 0d 99 1d 90 d7 0c 9c e6 88 59 78 f5 06 d9 e8 15 22 db 4e 09 84 26 4d dc 8d 07 0c 6f 9f 4b cb 27 84 69 ec 25 d4 d7 49 1d f9

### 14. server to client, at 0.848 s (to 6.464 s)

- TYPE `application/sx+xpress`; 5728 records, data of 4288 to 7288 bytes, 41742636 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×5727
- framed: 5728 frames, 41628076 bytes of data, 91648 bytes of tokens
- does not decompress: xmla: a compression block of 2001683894 bytes, 1580791163 compressed, is larger than is read; the first bytes: b6 45 4f 77 7b f5 38 5e 18 b7 92 c9 d4 c0 74 52 94 9e 22 f0 9a 76 a0 0a 16 5d 8d f6 e0 d5 b8 16 f5 3e a1 6d 3c 73 39 76 8b 8d e9 2e 2c c5 88 a3

### 15. client to server, at 6.501 s (to 6.501 s)

- TYPE `text/xml`; 1 records, data of 1134 to 1134 bytes, 1134 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1114 bytes of data, 16 bytes of tokens
- not readable as its type says: 1114 bytes, the first: 69 0d 87 86 00 17 96 58 48 ca ad ab d1 ad 66 47 bd 0f 6d c5 67 34 a2 63 1c 01 28 c9 3c 4f f2 ea bb 13 01 5d 70 e6 fa 6d cc f2 5f 27 aa 37 ad 2a 8d 55 85 f4 95 fa 09 26 6d 26 39 3c c2 f6 29 ca
- printable runs in it: "*P@`s}"

### 16. server to client, at 7.435 s (to 11.864 s)

- TYPE `application/sx+xpress`; 2011 records, data of 481 to 7288 bytes, 14649333 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×2010
- framed: 2011 frames, 14609113 bytes of data, 32176 bytes of tokens
- does not decompress: xmla: a compression block of 3609023836 bytes, 4244711152 compressed, is larger than is read; the first bytes: 5c 55 1d d7 f0 26 01 fd 62 ae 63 f0 82 6d 28 d9 0a 07 a5 ec 95 af 8a 8c b9 30 5c 92 30 94 f3 f6 22 50 8c 52 7b a4 eb 61 e1 3f 4b 9f fb 3e ad ca

### 17. client to server, at 13.609 s (to 13.624 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- not readable as its type says: 402 bytes, the first: c3 3a db eb 79 8b 9f 85 dc f4 3e 63 17 dd 80 6b a0 88 d2 32 67 58 5f 0a 45 25 04 e2 e4 09 04 f8 12 f4 87 03 34 d1 e4 c6 3a 52 94 12 a7 21 0b c9 5d 6d 88 fe ca 6b 32 1d d8 fe 6c 5a 29 b7 0a c0

### 18. server to client, at 13.625 s (to 13.625 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3179198182 bytes, 3572767875 compressed, is larger than is read; the first bytes: e6 b6 7e bd 83 1c f4 d4 28 8a fd cc 20 72 8f ce 60 af 60 83 59 70 bc 42 22 13 70 2d 59 6f 1a bc d2 79 34 b2 2f ba e0 20 34 cf 75 08 7a 77 93 ce
