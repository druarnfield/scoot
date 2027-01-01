# b-default

the native provider on net48; scenario reader; database scoot; setting ''; statement mdx-types.statement; more ; exit code 0; server's CPU until a second after the client ended 0.02 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.042 opened: server 16.0.42.209 through MSOLAP
0.070 ExecuteReader returned, 12 columns
0.073 1 rows read
0.076 closed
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

### 5. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 684 to 684 bytes, 684 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 664 bytes of data, 16 bytes of tokens
- not readable as its type says: 664 bytes, the first: 3d f5 45 02 0d e5 09 ab 1a 50 e6 a2 f6 1f 53 ac d8 de 64 fe b0 d1 04 64 de 4a 92 2b 3f 37 bd 18 dc 54 f5 10 63 cf 84 82 33 ca 8c b2 f1 ed 6b b7 2c 7c e3 21 5a 1e b1 cb ed 73 4a 10 13 6d ec a0
- printable runs in it: "=M/-WV"

### 6. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 1091213245 bytes, 2195622033 compressed, is larger than is read; the first bytes: bd 97 0a 41 91 88 de 82 7c d9 3f 17 e0 80 f7 eb 94 90 94 e4 b7 47 66 32 8b 3a 37 a3 94 70 ab 2e b5 ca e0 f2 39 74 52 db f6 53 df db b4 4c b0 32

### 7. client to server, at 0.005 s (to 0.006 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- not readable as its type says: 845 bytes, the first: 34 94 78 cd 0c 86 f2 15 cb b1 5a 2a 93 95 09 3c 19 f8 a2 39 a2 d1 01 d5 5b e7 a1 46 1b f4 a3 05 47 b1 94 a4 54 aa f2 79 6c 48 48 a5 7a 64 dc eb 17 ca 5f 45 1b 39 35 f6 e3 c4 d1 4d 33 86 5a 87
- printable runs in it: ",-[+x#" "IkzzmG"

### 8. client to server, at 0.006 s (to 0.006 s)

- TYPE `text/xml`; 1 records, data of 908 to 908 bytes, 908 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 888 bytes of data, 16 bytes of tokens
- not readable as its type says: 888 bytes, the first: 05 cf 4c 42 99 db 31 7c 7c 85 21 c7 da 7a 8e 42 89 a1 d1 12 42 46 85 53 9c d0 b4 7e 75 ce 03 34 19 69 30 c0 b4 61 aa e9 d1 af 8c 6c 3f d0 f8 d2 4e 40 56 ca c4 72 8d b3 26 ec 2b 37 fb 07 7d 93
- printable runs in it: "w*!:b;xK" "ft%MC[" "-n!Ys~" "t/ivgX"

### 9. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 475 to 475 bytes, 475 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 455 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 1153174861 bytes, 943163518 compressed, is larger than is read; the first bytes: 4d 0d bc 44 7e 88 37 38 4a b7 2d ca 9a 15 4f cf df 35 cc bb 22 c4 97 15 9f 71 54 97 ee 90 a5 e2 23 32 37 84 05 de b0 9c 0b a6 01 23 7f 5d a5 fa

### 10. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 1 records, data of 1098 to 1098 bytes, 1098 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1078 bytes of data, 16 bytes of tokens
- not readable as its type says: 1078 bytes, the first: 32 14 1f 55 22 cb 8c 80 ae a5 20 56 16 18 32 e6 61 02 25 97 4c 09 dd a7 30 83 82 cf 40 01 47 7b fa 79 76 37 4c 13 3f ba e7 96 c5 74 a8 c3 fa 3f 1c cb ff ab 2f 1e 4b b9 54 20 65 41 df ac 1d ed
- printable runs in it: "ob7`LY"

### 11. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 1916 to 1916 bytes, 1916 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1896 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3146255316 bytes, 1900396848 compressed, is larger than is read; the first bytes: d4 0b 88 bb 30 c1 45 71 4c 0b 8a 40 d7 71 0c ca 0f 6a 53 a7 a6 96 77 03 fc 6b ba 3e 67 66 af bd bc fe 51 44 c0 18 35 b9 7c 9d 35 aa 4a 2a 9b 22

### 12. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 2134 to 2134 bytes, 2134 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2114 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 4087399289 bytes, 2762407549 compressed, is larger than is read; the first bytes: 79 c3 a0 f3 7d fe a6 a4 35 35 6b f6 5c e0 a8 70 cf 4d 99 7e 85 ff 1f a9 b6 c6 c8 61 c9 bb 35 f5 92 7d 34 41 95 45 37 3d 64 52 69 10 66 ac b4 e5

### 13. client to server, at 0.010 s (to 0.010 s)

- TYPE `text/xml`; 1 records, data of 1699 to 1699 bytes, 1699 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1679 bytes of data, 16 bytes of tokens
- not readable as its type says: 1679 bytes, the first: 76 ea 4b f8 7d 8a 58 d0 ba 7b a9 f6 cd 43 af 7a 7b 2d 7f ae 45 ac 37 b9 c4 51 59 58 46 1e 3f d1 5c dd 81 6a 6d 77 37 86 3a bc 29 fe 47 7c 22 45 52 95 e4 f6 54 60 21 bd b5 ff 18 c0 b7 80 94 ba
- printable runs in it: "WuigPZG" "\\\\-Cf?" "Hr$3c "

### 14. server to client, at 0.042 s (to 0.042 s)

- TYPE `application/sx+xpress`; 1 records, data of 3767 to 3767 bytes, 3767 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 3747 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 1207596853 bytes, 4278175964 compressed, is larger than is read; the first bytes: 35 77 fa 47 dc c8 ff fe fe f7 a0 0f ea dd 6c e8 90 52 b9 35 ea 2b c7 8e 59 1b 5c 78 8c f2 42 f0 6d 10 5c fa fa 41 0d a9 58 ae 16 da 38 0f d3 85

### 15. client to server, at 0.045 s (to 0.045 s)

- TYPE `text/xml`; 1 records, data of 1729 to 1729 bytes, 1729 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1709 bytes of data, 16 bytes of tokens
- not readable as its type says: 1709 bytes, the first: f3 76 1d 51 6f 7e bd 9a e7 27 3f cf b2 46 7a a0 08 4b 3c 59 4d 31 de 15 8c 5e b7 0d ba 45 68 61 9b fc 7c 15 ac 44 a3 0d 73 84 11 8f 82 7f d9 4d 8c 64 d3 7d a1 ec dc 52 ed c8 25 42 b5 50 3f a9
- printable runs in it: "okecJR" "$`IeAw)" "upD0IN" "|3 Fni"

### 16. server to client, at 0.046 s (to 0.046 s)

- TYPE `application/sx+xpress`; 1 records, data of 1424 to 1424 bytes, 1424 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1404 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 163088741 bytes, 3741529831 compressed, is larger than is read; the first bytes: 65 89 b8 09 e7 36 03 df bb 66 d1 2a ae 7a 18 77 cf ec 70 d4 7b 4a b3 e5 bb ab ef f7 99 39 ff 8a 08 56 89 95 cc 7e 64 2c ce 00 c9 79 50 35 01 81

### 17. client to server, at 0.047 s (to 0.052 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- not readable as its type says: 402 bytes, the first: 5a ff 7a 97 10 ce 2b 8f b7 47 0c 91 46 c8 0c 21 19 a5 90 02 28 35 3b 00 e9 a7 7f df 03 ca da 10 9c 5e 98 55 96 53 46 cd 4c d5 fa 30 03 05 50 22 f5 d1 2c f4 1b 83 b7 cf b6 c3 7f 4f a6 6d 58 3e
- printable runs in it: "Fq,osv$?"

### 18. server to client, at 0.052 s (to 0.052 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3041107164 bytes, 2902331596 compressed, is larger than is read; the first bytes: dc 9c 43 b5 cc 10 fe ac a2 00 b0 f8 48 a7 53 f6 22 8c 15 ed 17 a2 e4 25 7e 4f f3 f7 1f d5 14 30 85 e1 54 c3 d5 25 7f 81 13 23 a1 a0 e5 cf 6b 3d
