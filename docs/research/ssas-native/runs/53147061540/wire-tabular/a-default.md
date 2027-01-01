# a-default

the native provider on net48; scenario reader; database scoot; setting ''; statement mdx-types.statement; more ; exit code 0; server's CPU until a second after the client ended 0 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.062 opened: server 16.0.42.209 through MSOLAP
0.071 ExecuteReader returned, 12 columns
0.073 1 rows read
0.077 closed
```

## conn-1: 8520 bytes to the server in 9 messages, 13484 bytes to the client in 9 messages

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
- not readable as its type says: 664 bytes, the first: bf fe fb a2 f3 79 0e fb 53 d3 0b 42 fd ef 45 87 0d 04 2a 1a b8 9e 71 6c 87 1f 9b 48 6b 9e b2 86 fc e7 05 5d 17 4f 70 6e 6d ed db 2c 38 c7 6c 5a 75 84 82 1b ce ca d5 93 54 2f 61 d5 02 89 19 23
- printable runs in it: "NW!(J<"

### 6. server to client, at 0.004 s (to 0.004 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2429087796 bytes, 2203421450 compressed, is larger than is read; the first bytes: 34 f0 c8 90 0a 8b 55 83 04 d1 46 75 cc 5c 94 c6 ad bb 07 63 96 c0 69 14 76 4e 7a 05 9d 4b 1c 67 be 88 c9 75 27 45 1c 32 f2 40 ff fb ac 55 cb 9d

### 7. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- not readable as its type says: 845 bytes, the first: 78 c7 67 85 4f b5 f2 36 d1 2a f2 97 c4 d1 4b 1d c3 c9 9e 61 1f 02 4f 5c 37 d1 b5 d5 e4 d0 28 d3 c5 fb c0 c4 b6 5c e0 45 8c 2e a4 e1 b4 2c c1 26 73 aa c8 7e 18 f2 a0 c6 83 1a ea 35 e1 45 52 b4
- printable runs in it: "r+T<C`"

### 8. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 908 to 908 bytes, 908 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 888 bytes of data, 16 bytes of tokens
- not readable as its type says: 888 bytes, the first: ea ad 71 0e 1f c7 81 51 60 23 e6 5a 15 ef d8 a0 82 84 22 de cf 67 25 01 3e 47 f6 d7 04 6f ff 3b 8b 69 82 8c b4 0d 0c 21 91 e5 bd 08 1a 9b d0 87 c0 84 a9 99 f5 f8 e7 d6 b8 8f 6a d0 af bd 7d f3

### 9. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/sx+xpress`; 1 records, data of 476 to 476 bytes, 476 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 456 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2770728848 bytes, 2673970151 compressed, is larger than is read; the first bytes: 90 f7 25 a5 e7 8b 61 9f a5 8a 94 08 f3 87 a6 b6 dd 8a 26 ec 05 c5 99 5f 44 93 45 4c a8 a8 38 a2 db 3f 82 a6 dd dc 5d 67 46 d9 e0 91 50 fe 09 8d

### 10. client to server, at 0.006 s (to 0.006 s)

- TYPE `text/xml`; 1 records, data of 1098 to 1098 bytes, 1098 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1078 bytes of data, 16 bytes of tokens
- not readable as its type says: 1078 bytes, the first: ad 8f 50 47 5b f9 03 d4 dd df 4d 93 0d 84 30 20 b8 f1 7a 1c 67 b2 24 95 b9 2f 4d 8d d9 3f 04 11 d9 54 dd 34 e4 95 29 57 b9 05 11 de d7 2c 06 63 60 34 e6 1a b8 f0 9c 00 de 93 fe 88 15 09 c7 ea
- printable runs in it: "/wxYf~Q" "ng:sZn"

### 11. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 1916 to 1916 bytes, 1916 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1896 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 4162551168 bytes, 2141266773 compressed, is larger than is read; the first bytes: 80 7d 1b f8 55 23 a1 7f 13 9f 5d 45 3d a6 c5 b3 29 36 71 6f e8 61 1a 6a 7c 22 76 c9 f9 58 7f 1f 59 b6 95 78 7f e0 c4 49 0e 47 b2 e5 bf 0f 03 b7

### 12. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 2134 to 2134 bytes, 2134 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2114 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2996623550 bytes, 1598995233 compressed, is larger than is read; the first bytes: be d8 9c b2 21 bb 4e 5f cb 83 96 f0 22 c7 83 ce 56 27 0c 75 48 1b ca 71 ea fd d4 0f 76 66 5e 5c 53 50 4f 3c b6 82 41 2b ed 9f eb d9 0c 8d 4e 6e

### 13. client to server, at 0.014 s (to 0.014 s)

- TYPE `text/xml`; 1 records, data of 1699 to 1699 bytes, 1699 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1679 bytes of data, 16 bytes of tokens
- not readable as its type says: 1679 bytes, the first: a0 92 1b 72 7a ec c3 5f 2b 36 b7 6a 09 43 74 af 2d de 96 2d 25 f9 ac 11 4f 30 64 59 d7 1d 74 10 42 6d 5c 92 ea a5 63 d4 c7 b9 49 92 cb 60 8f 90 e5 72 5a 79 14 84 c2 36 dc 6a 45 c4 9b c4 4e 96
- printable runs in it: "j+~eo;i_ld~" "/]3M'=l" "R~mP*Zr" "O5:)RR" "O/R[p*"

### 14. server to client, at 0.024 s (to 0.024 s)

- TYPE `application/sx+xpress`; 1 records, data of 3767 to 3767 bytes, 3767 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 3747 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2475508205 bytes, 1318423121 compressed, is larger than is read; the first bytes: ed 41 8d 93 51 8a 95 4e b3 6c d2 0b 13 8c bb b0 c9 5e f2 29 65 25 b9 eb b0 2b c1 14 b8 8d 6a 0b 88 b2 6d 6c ed c0 10 57 ec 45 8b b2 b5 a8 44 2b

### 15. client to server, at 0.024 s (to 0.024 s)

- TYPE `text/xml`; 1 records, data of 1729 to 1729 bytes, 1729 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1709 bytes of data, 16 bytes of tokens
- not readable as its type says: 1709 bytes, the first: 2e 4a 9d e3 28 8e a4 d6 4a fd 1f 02 f9 8b 18 f7 40 e8 4a 93 a9 35 81 1e b9 07 69 f3 5e ad d7 7f ec 76 ae 55 a3 c0 0f de 51 b5 d7 10 b5 8a 8e 4b 8d 78 fe cd d3 12 7d 40 b1 ff 31 c1 f9 ee 3c ab
- printable runs in it: "*J= d " "q^1oS-59"

### 16. server to client, at 0.025 s (to 0.025 s)

- TYPE `application/sx+xpress`; 1 records, data of 1424 to 1424 bytes, 1424 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1404 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2047237103 bytes, 524471874 compressed, is larger than is read; the first bytes: ef 5b 06 7a 42 ce 42 1f f2 b9 9d 94 b1 1a 70 9a 6d fc d7 60 28 b5 34 e0 84 87 72 13 bb cb eb b5 2a 68 c8 ac e5 8a bc 5c 50 8d 37 83 8d f4 52 08

### 17. client to server, at 0.031 s (to 0.031 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- not readable as its type says: 402 bytes, the first: 97 6b 89 f1 30 62 60 db 60 d8 4f 8c e6 50 d9 1f cd e4 d3 3c 83 58 9e 5e 4f f4 11 80 0c ef 9b da ba b5 b6 62 1e 84 a0 cb 23 79 ed 9b bb 9d 2f 43 44 b0 ad 9b 4d 89 a8 f7 e2 32 cf 65 7a 3a cb b3

### 18. server to client, at 0.031 s (to 0.031 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 4132700806 bytes, 3978162641 compressed, is larger than is read; the first bytes: 86 02 54 f6 d1 f1 1d ed a5 75 58 d0 ed 76 9b 29 82 34 79 d3 e9 ad af a7 9d be 53 90 5f 06 fd 3b 61 61 dc 3c b6 b7 cd 13 ba 92 c1 75 06 1c df f5
