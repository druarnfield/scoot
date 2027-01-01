# a-default-long

the native provider on net48; scenario reader; database benchmd; setting ''; statement 1-dense.mdx; more ; exit code 0; server's CPU until a second after the client ended 24.47 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.056 opened: server 16.0.42.209 through MSOLAP
30.929 ExecuteReader returned, 5 columns
36.361 2000000 rows read
36.389 closed
```

## conn-1: 7296 bytes to the server in 9 messages, 105461096 bytes to the client in 9 messages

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

### 3. client to server, at 0.003 s (to 0.003 s)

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

### 5. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 684 to 684 bytes, 684 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 664 bytes of data, 16 bytes of tokens
- not readable as its type says: 664 bytes, the first: 30 6f 14 87 39 94 ff fa 28 22 b3 44 e6 ea 9e c9 3b 1d 8a 10 68 07 c6 c1 fa 27 aa 8c 43 90 f7 07 e8 61 3e ee d6 bd f4 d9 f2 9d 0f 51 36 ab e4 67 d7 51 45 76 ba 48 87 60 99 a4 9c eb 32 cd 34 e0
- printable runs in it: "<J$0oS"

### 6. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2599169788 bytes, 1077272131 compressed, is larger than is read; the first bytes: fc 2e ec 9a 43 de 35 40 af 98 86 18 30 fc 08 6a 50 5d 0d cf da 6d 1a bc 08 32 28 b5 7b aa 0c 3a 64 72 94 30 a8 56 a5 86 b6 63 ef e2 00 94 31 79

### 7. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- not readable as its type says: 845 bytes, the first: e3 4c b0 37 75 73 8a 4b 06 36 12 20 ad 59 88 f4 f8 6f 1c 1e 6b ae 6f c7 dc ff cd 6b 8f 76 7a 59 b9 38 96 b2 c3 4a 89 3b ca 85 dc e5 2a a7 c9 57 eb 08 54 d4 d7 cb a9 c8 72 a3 89 91 3b 8a 45 29
- printable runs in it: "Dw~(iP" "X-Jo8:" "*_QoEFx\\2"

### 8. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 475 to 475 bytes, 475 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 455 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 700965247 bytes, 912463072 compressed, is larger than is read; the first bytes: 7f e1 c7 29 e0 14 63 36 4c cf 53 44 8c 5d d7 30 1d b9 4b b3 3f 57 67 51 72 fc 27 d8 e7 b5 14 32 90 2b f2 bc f2 48 88 78 75 e9 17 5a f8 72 81 ac

### 9. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 1 records, data of 910 to 910 bytes, 910 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 890 bytes of data, 16 bytes of tokens
- not readable as its type says: 890 bytes, the first: 88 b6 5f 85 77 2e 7d 3b 56 70 f5 6b 1b f0 31 a0 99 20 50 22 29 35 98 15 ac a8 eb 80 80 0b 6e 13 62 a4 2f a8 44 4d 41 33 ba f3 44 c4 d8 be d6 da d0 be 13 45 06 dc e3 29 12 7b 60 f0 cc 2c b7 25
- printable runs in it: "w.};Vp"

### 10. server to client, at 0.008 s (to 0.008 s)

- TYPE `application/sx+xpress`; 1 records, data of 1920 to 1920 bytes, 1920 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1900 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 1942795770 bytes, 62936878 compressed, is larger than is read; the first bytes: fa b5 cc 73 2e 57 c0 03 36 59 b6 d1 db 0a a4 80 a6 88 0a 56 2f b6 74 fc 37 2e 68 64 e8 07 2b 04 7a a2 39 23 db c0 7b bc a1 d3 6f 09 63 6c 5a 4a

### 11. client to server, at 0.009 s (to 0.009 s)

- TYPE `text/xml`; 1 records, data of 1100 to 1100 bytes, 1100 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1080 bytes of data, 16 bytes of tokens
- not readable as its type says: 1080 bytes, the first: 0a aa 97 83 8c 8f 3c 13 b5 c5 21 68 43 42 8e 78 7a c8 be 25 af 37 28 2c c7 e8 a5 b3 85 50 b4 08 5d 26 68 f9 18 13 6c 97 da 52 44 e0 2f 22 24 30 1e ce 02 73 7d c6 ed eb 5d 33 7b fb 26 d5 f3 53

### 12. server to client, at 0.009 s (to 0.009 s)

- TYPE `application/sx+xpress`; 1 records, data of 2146 to 2146 bytes, 2146 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2126 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2998360451 bytes, 1146214022 compressed, is larger than is read; the first bytes: 83 59 b7 b2 86 d6 51 44 c0 90 ec 15 a3 fe 18 b3 db 60 c1 b7 d9 d0 de de 18 18 47 51 09 c0 49 17 69 b1 9c a5 4e a1 bb e2 2a 47 84 41 8d 46 e1 9a

### 13. client to server, at 0.026 s (to 0.026 s)

- TYPE `text/xml`; 1 records, data of 1085 to 1085 bytes, 1085 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1065 bytes of data, 16 bytes of tokens
- not readable as its type says: 1065 bytes, the first: 93 af 79 5b 27 2b 88 2d c9 b2 4b 68 d1 40 32 a1 f4 8e 2d 56 13 1d 69 6b 31 e6 3d 77 1f 23 c7 69 48 87 2f 29 cd 53 e2 3a e1 31 0f be 52 af 3c 2b de b8 da 00 04 2d dd 13 94 fe 83 93 99 c1 1a b5
- printable runs in it: "@2OdAG{_" "[b1%v@"

### 14. server to client, at 1.779 s (to 20.644 s)

- TYPE `application/sx+xpress`; 10557 records, data of 5902 to 7288 bytes, 76938002 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×10556
- framed: 10557 frames, 76726862 bytes of data, 168912 bytes of tokens
- does not decompress: xmla: a compression block of 3455585004 bytes, 474399295 compressed, is larger than is read; the first bytes: ec 0a f8 cd 3f c2 46 1c 8d eb 05 75 28 ca 5f a3 68 0f 91 5c db 39 a8 da af 0f 5d ca cb d4 02 ca 39 12 68 c9 64 94 f0 23 13 d2 ba 87 82 fd de 8f

### 15. client to server, at 21.666 s (to 21.666 s)

- TYPE `text/xml`; 1 records, data of 1115 to 1115 bytes, 1115 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1095 bytes of data, 16 bytes of tokens
- not readable as its type says: 1095 bytes, the first: b3 5c 18 2d 60 96 ad 4f 7c c5 e6 b5 08 f0 98 51 42 d6 ff e0 a5 1e f2 f8 da 8b 18 3c 2e 23 6d be 1b dd 16 59 15 13 8a 93 5d 5c 52 d9 14 1e 98 75 dc c9 d2 17 4c b5 31 2c 3e 6d 82 7d c5 f3 bb dd
- printable runs in it: "ktWJRN" "j4bk4C(9Y%"

### 16. server to client, at 23.752 s (to 30.799 s)

- TYPE `application/sx+xpress`; 3889 records, data of 5739 to 7288 bytes, 28341455 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×3888
- framed: 3889 frames, 28263675 bytes of data, 62224 bytes of tokens
- does not decompress: xmla: a compression block of 3839982589 bytes, 2304864740 compressed, is larger than is read; the first bytes: fd 7b e1 e4 e4 71 61 89 07 d8 f5 32 e5 a3 f9 07 45 23 2f 3b 70 d7 47 ad 19 80 a8 31 7a ff 24 94 a7 b9 92 32 cd f4 5a 98 f8 5d b8 51 66 95 18 05

### 17. client to server, at 36.352 s (to 36.357 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- not readable as its type says: 402 bytes, the first: 1a c1 6d a2 cb a3 19 77 bd 9b 58 8a 27 88 6b 34 fd ca 85 0a 04 a1 d8 cd 1d 53 eb c2 f4 d6 e7 dc f9 c0 09 79 a6 92 05 46 1f 6d f2 2c 85 8f c5 f4 85 82 f7 a3 aa 9c 94 e8 69 74 7e 20 d0 49 ce e7

### 18. server to client, at 36.358 s (to 36.358 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2870037759 bytes, 2479278272 compressed, is larger than is read; the first bytes: ff 4c 11 ab c0 c8 c6 93 6c 07 8d f8 5d 5b 05 50 3b 53 bb 1b 05 0c c4 20 5e 72 28 95 f8 4d a2 a2 6c 91 89 c2 f6 22 00 62 99 f0 98 2a 5c 81 39 96
