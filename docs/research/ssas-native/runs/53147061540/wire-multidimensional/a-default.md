# a-default

the native provider on net48; scenario reader; database awmd; setting ''; statement mdx-types.statement; more ; exit code 0; server's CPU until a second after the client ended 0.03 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.056 opened: server 16.0.42.209 through MSOLAP
0.101 ExecuteReader returned, 12 columns
0.105 1 rows read
0.110 closed
```

## conn-1: 8536 bytes to the server in 9 messages, 34784 bytes to the client in 9 messages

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
- not readable as its type says: 664 bytes, the first: be e2 14 1a 67 54 ea 70 e1 7a 84 90 85 d1 91 a4 1f ab 81 68 96 93 90 47 de b2 53 5c 5e 4b 6e b0 e6 96 77 2d 69 da 35 b6 b1 d4 0a ee 4c 06 53 37 52 94 6a ed 6d ea ec 2c bf 56 7b 9d 99 23 b2 20
- printable runs in it: "9*G_Al"

### 6. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3966210306 bytes, 1144416868 compressed, is larger than is read; the first bytes: 02 91 67 ec 64 6a 36 44 bf 45 fc ac 10 dd 6a 9e 8f 96 c6 da 82 d6 fd 42 20 51 ef 42 9c 57 43 a1 36 bf 08 33 67 7e 51 3d b8 fb 09 58 eb 09 de 40

### 7. client to server, at 0.006 s (to 0.007 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- not readable as its type says: 845 bytes, the first: c2 50 82 1f e8 f0 64 5f ea f1 1f c8 56 9b 53 d9 65 7b f5 54 59 32 68 3d a8 ab ad a5 b4 8a 88 67 81 4e cf 98 7b f5 75 00 3d a0 98 dc 32 d5 43 71 7b f7 43 a2 32 d8 93 ff 14 4b 78 7b 30 23 74 49
- printable runs in it: "Kx{0#tI" "L$!eFi"

### 8. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 476 to 476 bytes, 476 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 456 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 842144661 bytes, 104282693 compressed, is larger than is read; the first bytes: 95 1b 32 32 45 3a 37 06 0c b7 3e 5c 75 41 03 ef 3b 97 97 9d 86 07 58 e9 72 15 b0 8f 37 09 7f ac ed 49 92 ee b0 ac 9b 51 20 69 52 c3 0e 24 0b 3f

### 9. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 1 records, data of 907 to 907 bytes, 907 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 887 bytes of data, 16 bytes of tokens
- not readable as its type says: 887 bytes, the first: fd bc d4 8e cc e9 69 b2 e0 7a 59 35 53 d1 68 4c 20 c7 aa b1 43 8a 21 e7 2f c2 ad 83 b0 98 d6 3d 30 91 a2 a4 45 bf 93 41 b9 ee 6d 01 36 eb b6 1e e1 30 27 d7 25 fb ba d2 c1 3d b6 6c 83 9a fd 99

### 10. server to client, at 0.008 s (to 0.008 s)

- TYPE `application/sx+xpress`; 1 records, data of 1916 to 1916 bytes, 1916 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1896 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 1090209643 bytes, 166738632 compressed, is larger than is read; the first bytes: 6b 47 fb 40 c8 3a f0 09 4a 7a 3e 5e 83 81 e3 88 2e 40 7f 21 64 6f f1 0b 5d f8 bd b6 d7 eb f3 47 2e bc 86 f8 fe 87 ee 67 37 52 69 18 89 2f ed dd

### 11. client to server, at 0.008 s (to 0.008 s)

- TYPE `text/xml`; 1 records, data of 1097 to 1097 bytes, 1097 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1077 bytes of data, 16 bytes of tokens
- not readable as its type says: 1077 bytes, the first: e9 fe eb 24 0f a4 d4 b7 60 2c 07 ea 7f 7d bc 38 b8 22 04 cd 53 4e 0a 5b d1 a3 70 9c b4 23 8a a7 40 81 f5 c6 e5 35 03 5d bf 36 73 3a b5 cd a2 fb 49 60 ef 15 cd 93 fd a3 2c c3 d4 44 6f 28 ec be
- printable runs in it: "gn_ZVw" "6w)~u>"

### 12. server to client, at 0.009 s (to 0.009 s)

- TYPE `application/sx+xpress`; 1 records, data of 2146 to 2146 bytes, 2146 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2126 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2464074998 bytes, 2327566733 compressed, is larger than is read; the first bytes: f6 cc de 92 8d d9 bb 8a c2 db 34 df 56 3c 56 90 07 94 0b 5f a3 a8 05 9a ef dc a8 94 ab c0 ee 8f b3 10 da 5f 91 8a fd 76 d9 fd e2 3e 00 35 b2 b9

### 13. client to server, at 0.025 s (to 0.025 s)

- TYPE `text/xml`; 1 records, data of 1708 to 1708 bytes, 1708 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1688 bytes of data, 16 bytes of tokens
- not readable as its type says: 1688 bytes, the first: d6 7c 1d de e8 1d ba d5 5a 44 ad 65 52 84 be 66 97 7d 72 51 cd 81 4d cf 12 07 2d 18 96 63 2e b6 33 6d 6e 12 93 09 c7 ca aa 63 5b 94 45 08 31 37 d7 c0 23 8b 33 cd 94 c7 5d 56 9c cb b5 81 e5 45
- printable runs in it: "FVa_{ " "H?CJgh"

### 14. server to client, at 0.057 s (to 0.062 s)

- TYPE `application/sx+xpress`; 4 records, data of 3182 to 7288 bytes, 25018 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×3
- framed: 4 frames, 24938 bytes of data, 64 bytes of tokens
- does not decompress: xmla: a compression block of 143962925 bytes, 718955730 compressed, is larger than is read; the first bytes: 2d b3 94 08 d2 64 da 2a 7c bf 05 b2 50 fd a7 7d 3d 11 6c c4 ea 17 06 a4 f5 5a 01 db 31 91 95 59 b3 5f 36 18 d6 57 a7 57 d3 1e 33 d6 04 16 26 ee

### 15. client to server, at 0.063 s (to 0.063 s)

- TYPE `text/xml`; 1 records, data of 1738 to 1738 bytes, 1738 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1718 bytes of data, 16 bytes of tokens
- not readable as its type says: 1718 bytes, the first: 2d a2 11 e4 3b eb 31 ab b4 00 ad 2f 41 58 a5 c7 0c e1 06 c7 67 df b6 44 9c b5 b9 de 63 4a 8c c4 04 8d 20 33 0c 6e 31 c7 c1 d4 6a f1 86 76 f7 eb bf fe bf cf 38 ee c2 96 25 23 6b db bc 26 7e 26
- printable runs in it: " lOa_+Y" "Z`2UW1" "BNC[nd" "eq@e<yw" "zZ( 0P" "Ouv)]P" "#-1t=]" "mBhXW>b"

### 16. server to client, at 0.067 s (to 0.067 s)

- TYPE `application/sx+xpress`; 1 records, data of 1424 to 1424 bytes, 1424 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1404 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3542868435 bytes, 2046641771 compressed, is larger than is read; the first bytes: d3 e1 2b d3 6b 46 fd 79 ac fc 05 45 87 44 47 2b 69 49 84 8a b3 ca 8b 7e 44 21 6a 2a 7e ce 21 ca 0d 11 1b 7b ff a8 89 b5 f2 76 35 f2 0a e0 7c fd

### 17. client to server, at 0.078 s (to 0.078 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- not readable as its type says: 402 bytes, the first: 8f 6e dd be 3f 16 cd 40 85 e4 47 40 7d 98 97 e5 cb b5 25 76 32 0b 0f 1e ae 1e d9 60 54 d5 c4 ed c5 ea 10 3c 59 3e 55 d4 69 5d 0e 76 64 ea 3e 56 a1 2f 65 b9 67 09 4a a8 77 5c 39 07 d3 76 2e 00
- printable runs in it: ";>UI\"."

### 18. server to client, at 0.078 s (to 0.078 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3509820895 bytes, 1817703004 compressed, is larger than is read; the first bytes: df 9d 33 d1 5c f2 57 6c 2a e9 1a 4a 0e 18 9c 92 7a cd 22 e2 5a cb 96 8d 71 65 eb b8 dc 7a 1e 0c 17 12 3b 9f 22 61 f3 fa 3e a0 0a 46 99 30 26 33
