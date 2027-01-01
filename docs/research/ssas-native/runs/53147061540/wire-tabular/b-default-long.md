# b-default-long

the native provider on net48; scenario reader; database bench; setting ''; statement 1-grid.mdx; more ; exit code 0; server's CPU until a second after the client ended 14.78 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.039 opened: server 16.0.42.209 through MSOLAP
14.286 ExecuteReader returned, 5 columns
16.332 1000000 rows read
16.348 closed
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

### 3. client to server, at 0.003 s (to 0.003 s)

- TYPE `text/xml`; 1 records, data of 402 to 402 bytes, 402 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 402 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>(a token of 170 characters, left out)</SspiHandshake></Authenticate></soap:Body></soap:Envelope>
```

### 4. client to server, at 0.003 s (to 0.003 s)

- TYPE `text/xml`; 1 records, data of 684 to 684 bytes, 684 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 664 bytes of data, 16 bytes of tokens
- not readable as its type says: 664 bytes, the first: ea 2b 5f 28 41 8a 45 eb 74 91 91 d4 3a fd 11 e5 20 1f d8 15 3d 9b f8 e3 ad 1c 0d a5 93 b3 9c 13 05 6c ef de 68 e0 1b 0c 01 1e 97 15 b5 c6 9f 56 9f 12 b0 64 f7 99 f6 bc 8a 0f e8 b4 72 62 59 83
- printable runs in it: "h *a;W"

### 5. server to client, at 0.003 s (to 0.003 s)

- TYPE `application/sx+xpress`; 1 records, data of 385 to 385 bytes, 385 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 385 bytes to 652
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 10, qname definitions 7 (the first at byte 146, the last at byte 616 of 652); flushes 0; extensions []; tokens: SQL-BINARY 1, SQL-NCHAR 2, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 10, ENDATTRIBUTES-TOKEN 2, ATTRIBUTE-TOKEN 2, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns:="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>(a token of 110 characters, left out)</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 6. server to client, at 0.004 s (to 0.004 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 4030836737 bytes, 1767426573 compressed, is larger than is read; the first bytes: 01 b0 41 f0 0d ca 58 69 60 3b 88 d6 22 00 96 ab 3d 00 42 81 27 17 cd 79 8c a9 d8 bc 2d cf da 6e ec 66 cd fe 04 56 0f 82 f9 28 e7 99 62 4b 9e 41

### 7. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- not readable as its type says: 845 bytes, the first: dd fe db 60 37 fb 0e 79 2d 7f ee ef 3b f2 fc 35 b8 a4 73 8c 2d 8e 49 64 a7 4b a9 14 af 58 69 67 5c 57 23 b5 de eb 45 69 04 54 e6 7f a0 90 e0 a5 c8 ac 8b 70 52 d6 63 4a 91 fe 3d 0e bf 4b 1b 10
- printable runs in it: "Xig\\W#" "`^xiydI:" "UQhi\"_" "=O5G9AWn"

### 8. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 908 to 908 bytes, 908 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 888 bytes of data, 16 bytes of tokens
- not readable as its type says: 888 bytes, the first: fd 9e ec 13 63 62 4a 2e a9 07 e4 6a b5 11 fa f6 e6 98 41 0c a6 7f 2e 00 a2 21 6a d0 50 a9 b3 e1 40 16 53 90 ec db 34 31 51 11 6e 20 1b 68 f6 bd 54 e3 b3 1a 75 9c 81 79 7c d0 2b 37 55 72 7a db
- printable runs in it: ":gybCj" "s'Z:[jNmr'" "t]O#T!"

### 9. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/sx+xpress`; 1 records, data of 475 to 475 bytes, 475 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 455 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 1793833744 bytes, 3492164669 compressed, is larger than is read; the first bytes: 10 bb eb 6a 3d 34 26 d0 57 30 e0 b5 0e 2a 10 19 1f 08 46 b5 c2 e0 57 36 21 d9 15 82 6c 53 57 c0 52 40 72 40 0a 57 7f 1d 8f 63 10 99 58 b0 da c2

### 10. client to server, at 0.006 s (to 0.006 s)

- TYPE `text/xml`; 1 records, data of 1098 to 1098 bytes, 1098 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1078 bytes of data, 16 bytes of tokens
- not readable as its type says: 1078 bytes, the first: 2d b0 61 46 4c 5f 28 ba 65 b5 d9 97 f7 37 7a b8 44 64 3a a7 dd 8d 6f 47 d2 44 10 44 9a 1e b5 c9 78 0c 0c f2 ea 22 7e ea 4b c2 e0 96 84 12 15 7f 91 07 94 7f 26 73 87 34 86 aa 9d fe 5b cb 3a 45
- printable runs in it: "q w&9/i"

### 11. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 1917 to 1917 bytes, 1917 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1897 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 301261756 bytes, 3772845120 compressed, is larger than is read; the first bytes: bc e3 f4 11 40 0c e1 e0 5f 50 ba 95 63 25 5d 30 b6 33 9b 29 ee 60 5b e9 1b ea e8 94 74 73 f0 8c 18 6f 11 01 e9 df f2 21 5f 1b 41 7a 97 4f 06 1e

### 12. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 2134 to 2134 bytes, 2134 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2114 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3970555935 bytes, 3973064303 compressed, is larger than is read; the first bytes: 1f e0 a9 ec 6f 26 d0 ec 1b f0 f4 4a e6 83 d8 d2 0a 50 4b 82 6d e4 65 dd a8 ea 3d f4 44 27 a1 35 30 2d fe d7 88 ac 8c 5b 21 21 6d aa 99 07 ba 4f

### 13. client to server, at 0.019 s (to 0.019 s)

- TYPE `text/xml`; 1 records, data of 1104 to 1104 bytes, 1104 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1084 bytes of data, 16 bytes of tokens
- not readable as its type says: 1084 bytes, the first: cb 7a 1f 7e 19 08 01 57 d0 ec ea 05 8a 46 67 02 13 55 e7 a4 da 79 3b 77 32 46 0b d9 77 91 50 c8 df f9 ce 2d d9 b9 51 41 9a d8 48 61 67 72 ae fc f0 69 90 e7 10 69 6d a9 b7 a2 bf 0b 3c bf da 31
- printable runs in it: "EXaM_DA" "`'qsu'"

### 14. server to client, at 3.064 s (to 9.023 s)

- TYPE `application/sx+xpress`; 5728 records, data of 4288 to 7288 bytes, 41742636 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×5727
- framed: 5728 frames, 41628076 bytes of data, 91648 bytes of tokens
- does not decompress: xmla: a compression block of 3353743816 bytes, 2864744365 compressed, is larger than is read; the first bytes: c8 11 e6 c7 ad 87 c0 aa 87 c0 62 77 e2 3c ab 97 4f c0 37 a7 57 b0 6d 42 1c d7 dd 64 c9 5b 5c 7d 9d c9 8e 26 b8 3a 14 90 b4 14 ce c9 91 dd 5c 8a

### 15. client to server, at 9.026 s (to 9.026 s)

- TYPE `text/xml`; 1 records, data of 1134 to 1134 bytes, 1134 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1114 bytes of data, 16 bytes of tokens
- not readable as its type says: 1114 bytes, the first: ee a6 52 4b e8 42 87 2b bc 7d a3 6f 78 0c 30 f2 63 eb 92 72 ee e5 25 fc c1 6b 50 10 83 78 11 b9 56 7c 8c 71 73 5e b4 29 11 10 23 92 6a 0e df 15 ed af 50 e6 9d 20 c6 7f 4e 0f 91 6a e8 bb 4b ca
- printable runs in it: "9+Be1Y"

### 16. server to client, at 9.971 s (to 14.262 s)

- TYPE `application/sx+xpress`; 2011 records, data of 481 to 7288 bytes, 14649333 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×2010
- framed: 2011 frames, 14609113 bytes of data, 32176 bytes of tokens
- does not decompress: xmla: a compression block of 2468467831 bytes, 1565492514 compressed, is larger than is read; the first bytes: 77 d4 21 93 22 85 4f 5d 6d f2 25 fc af df 73 51 2f c2 47 c6 eb 40 42 3c fc 96 48 04 34 bf 6b 40 2e a3 01 e5 08 76 37 56 b3 48 da 19 ff 8d d3 8b

### 17. client to server, at 16.322 s (to 16.325 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- not readable as its type says: 402 bytes, the first: 8a 25 c1 b7 02 94 a7 58 74 4e bb c8 50 79 e5 57 4d 2e dc 6e af 66 16 04 9c 81 84 76 71 6a c9 8a 4b 1f c2 91 bc 33 2a ea b3 bf 9f 95 44 31 24 4d d5 4c 97 60 ff ff be fd 18 31 79 7a f1 26 65 9d

### 18. server to client, at 16.326 s (to 16.326 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2552784721 bytes, 3877552983 compressed, is larger than is read; the first bytes: 51 67 28 98 57 c3 1e e7 6e db 61 e3 d2 36 8a 8a 64 8d 56 9f d4 7d a6 1b bf 99 74 42 e5 8c 69 60 1f 6a 09 ed 81 b1 65 9b 22 f6 8d 5a ab d2 9c 19
