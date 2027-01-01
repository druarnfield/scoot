# b-default-long

the native provider on net48; scenario reader; database benchmd; setting ''; statement 1-dense.mdx; more ; exit code 0; server's CPU until a second after the client ended 25.05 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.057 opened: server 16.0.42.209 through MSOLAP
31.084 ExecuteReader returned, 5 columns
36.563 2000000 rows read
36.588 closed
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
- not readable as its type says: 664 bytes, the first: 94 9f c9 ee c8 82 34 33 01 1f a0 8e 56 da cd 8e bb 3d 39 59 55 be 1c 9d 1c 0b 1d 9e 39 3b 20 74 39 d6 e6 5d 08 80 16 87 4a 0e 93 25 50 dc a7 f8 89 d7 ea 57 0c f7 98 90 fc 1f 6d 86 ee 84 46 3d
- printable runs in it: "k,8mVI" "!2bfpaS"

### 6. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3140094449 bytes, 4269753561 compressed, is larger than is read; the first bytes: f1 09 2a bb d9 44 7f fe 38 eb 65 fa 81 01 25 e8 9a d5 ca ae 8d 63 aa 08 b4 eb 1a 04 f8 cd 8d e3 90 50 1d 0f e2 2b 2d ca ff 3f 5a 8f 3e ff 19 71

### 7. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- not readable as its type says: 845 bytes, the first: 89 5a 94 26 07 28 ca 1e 75 ca de 25 73 e9 d9 71 35 88 44 b5 ba 47 2f 46 7e 99 f5 cc 02 38 e8 01 a0 c6 63 a2 b1 74 03 af 94 24 57 13 f0 ff 80 8a 91 21 62 df 33 83 99 e0 4a 6c eb 4c d6 ec 16 b2
- printable runs in it: "Rf_cy[^"

### 8. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 476 to 476 bytes, 476 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 456 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2490528985 bytes, 559204025 compressed, is larger than is read; the first bytes: d9 74 72 94 b9 c6 54 21 56 46 a3 fb 60 d2 a5 41 30 6d 09 75 d6 a5 93 72 ef 76 39 b3 64 78 1e d6 db 6f 99 93 0a 3f fa 10 48 4e 1e f9 77 dc 84 9c

### 9. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 1 records, data of 910 to 910 bytes, 910 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 890 bytes of data, 16 bytes of tokens
- not readable as its type says: 890 bytes, the first: 59 63 4e 3f 25 00 a4 f8 1a 50 22 93 81 57 d8 51 e6 5b 97 21 75 87 60 5f b8 fe 54 01 c6 a0 cd 6d dc 05 e7 ec 5c 95 8c 71 77 e2 36 e5 c0 8e d4 ba dc fc 99 72 af fa 20 33 a5 5f 85 17 e6 ed 56 21
- printable runs in it: "r4!d#@A" "31G*/&"

### 10. server to client, at 0.009 s (to 0.009 s)

- TYPE `application/sx+xpress`; 1 records, data of 1920 to 1920 bytes, 1920 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1900 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 520770408 bytes, 780819126 compressed, is larger than is read; the first bytes: 68 53 0a 1f b6 5a 8a 2e 10 8e d1 cc a0 22 ca 96 0c 11 06 f4 b8 58 74 b6 df 7d 05 45 12 60 de 19 e5 e8 30 5d 16 0d 1c 51 fc 67 1a ae 38 4a d7 85

### 11. client to server, at 0.010 s (to 0.010 s)

- TYPE `text/xml`; 1 records, data of 1100 to 1100 bytes, 1100 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1080 bytes of data, 16 bytes of tokens
- not readable as its type says: 1080 bytes, the first: 48 c8 bb 9f e5 ce 5c fd 9b 02 e4 7f f1 77 b4 56 93 61 63 04 ac 88 18 3c 2d 5d bb 4e 33 d4 f1 7f 30 a0 60 9f 20 1f e3 46 9e 28 89 e0 56 a1 0b 7f dd 48 5a b1 0f 82 51 5d 77 e1 ab dd 5a 24 5f 8b
- printable runs in it: ";0c&6x"

### 12. server to client, at 0.010 s (to 0.010 s)

- TYPE `application/sx+xpress`; 1 records, data of 2146 to 2146 bytes, 2146 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2126 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2456180021 bytes, 2898111888 compressed, is larger than is read; the first bytes: 35 55 66 92 90 ad bd ac 62 56 05 d3 69 54 c2 cf cb 78 d5 6d 9b bf d3 b8 44 1c 77 c8 b2 77 7f 19 a5 6f 3d 5e 49 22 7e d4 ff b9 ef 21 95 77 d2 03

### 13. client to server, at 0.032 s (to 0.032 s)

- TYPE `text/xml`; 1 records, data of 1085 to 1085 bytes, 1085 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1065 bytes of data, 16 bytes of tokens
- not readable as its type says: 1065 bytes, the first: 6c 83 46 6e 34 ae 52 6b 0e 64 1b c8 60 64 43 c7 01 95 ce 55 c6 77 c6 3b 94 63 3d a5 d0 03 75 93 2b cd f0 dd 16 54 70 55 9e 62 48 5c 31 a4 bb f4 b2 71 27 e7 8a 32 1e ab d2 b3 51 9f ed 25 a1 93
- printable runs in it: "/bh(/x" "rg~6f4/"

### 14. server to client, at 2.039 s (to 20.825 s)

- TYPE `application/sx+xpress`; 10557 records, data of 5902 to 7288 bytes, 76938002 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×10556
- framed: 10557 frames, 76726862 bytes of data, 168912 bytes of tokens
- does not decompress: xmla: a compression block of 190662415 bytes, 149345937 compressed, is larger than is read; the first bytes: 0f 47 5d 0b 91 d6 e6 08 d6 1c 9f a6 62 71 1d 23 4f 6f 1c 85 7f c2 1d ce 82 6c d2 97 ed 45 62 b8 b7 55 0d 6a d0 e3 5d 80 0b 21 0f eb 26 06 a3 bc

### 15. client to server, at 21.813 s (to 21.813 s)

- TYPE `text/xml`; 1 records, data of 1115 to 1115 bytes, 1115 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1095 bytes of data, 16 bytes of tokens
- not readable as its type says: 1095 bytes, the first: 27 67 e5 d0 f1 c4 37 fb 02 56 00 1e 63 49 23 03 cc 30 ef 15 48 fe 68 47 19 f4 8f 97 d1 f1 83 d9 6d 8a 1a 63 02 10 4d 34 45 97 ba 2d 80 f2 1e a1 a8 99 51 64 59 63 6c 7f 8e 80 65 de 92 a9 2d d8
- printable runs in it: "@FF@,D" "ci&&5\\" "sPIlI*"

### 16. server to client, at 23.815 s (to 30.932 s)

- TYPE `application/sx+xpress`; 3889 records, data of 5739 to 7288 bytes, 28341455 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×3888
- framed: 3889 frames, 28263675 bytes of data, 62224 bytes of tokens
- does not decompress: xmla: a compression block of 3824864634 bytes, 4053437024 compressed, is larger than is read; the first bytes: 7a cd fa e3 60 8a 9a f1 0b dc c3 1e de 70 de 6c be b3 16 0a 4c 8c 55 3a 41 80 51 ea 59 da 3e 80 6c 59 03 2b 4e 86 6c 18 c8 a8 ec 2f dc 12 1b ff

### 17. client to server, at 36.553 s (to 36.555 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- not readable as its type says: 402 bytes, the first: 9f fe 7c 27 a2 06 f0 de ca 3b f8 84 35 6b d6 52 6f 85 c2 66 6a 2d f4 51 54 57 88 93 91 55 20 70 e7 40 8e 34 4a 15 70 7d 1d 82 9f 57 f2 26 6e bd 10 60 3b 2c fa 68 ff 15 74 99 df c4 dc 21 00 75
- printable runs in it: ".y1~KU"

### 18. server to client, at 36.556 s (to 36.556 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3293278709 bytes, 919129649 compressed, is larger than is read; the first bytes: f5 71 4b c4 31 ce c8 36 62 69 b0 ba 1e 47 e9 0b c2 66 2d f3 56 b7 06 fd 2c 9b cf 6a 4f db 6d 79 dd 6d 5b dc 96 c5 5a 28 55 7a 4f e0 eb 98 dd e5
