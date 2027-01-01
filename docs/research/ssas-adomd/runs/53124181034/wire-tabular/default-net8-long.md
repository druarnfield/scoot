# default-net8-long

runtime net8; scenario reader; database bench; setting ''; statement 1-grid.mdx; more ; exit code 0; server's CPU until a second after the client ended 11.25 s

What the client said:

```
scenario reader as runnervm4wwbs\scootreader on .NET 8.0.34, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
2.251 opened: server 16.0.42.209, session one
3.640 ExecuteReader returned, 5 columns
13.337 1000000 rows read
13.345 closed
```

## conn-1: 6028 bytes to the server in 7 messages, 54388856 bytes to the client in 7 messages

### 1. client to server, at 0.000 s (to 0.000 s)

- TYPE `text/xml`; 1 records, data of 416 to 416 bytes, 416 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- text XML, 416 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Body>
    <Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext">
      <SspiHandshake>YIGABgYrBgEFBQKgdjB0oDAwLgYKKwYBBAGCNwICCgYJKoZIgvcSAQICBgkqhkiG9xIBAgIGCisGAQQBgjcCAh6iQAQ+TlRMTVNTUAABAAAAt7II4gkACQA1AAAADQANACgAAAAKAHxPAAAAD1JVTk5FUlZNNFdXQlNXT1JLR1JPVVA=</SspiHandshake>
    </Authenticate>
  </Body>
</Envelope>
```

### 2. server to client, at 0.001 s (to 0.001 s)

- TYPE `text/xml`; 1 records, data of 607 to 607 bytes, 607 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- text XML, 607 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oYH2MIHzoAMKAQGhDAYKKwYBBAGCNwICCqKB3QSB2k5UTE1TU1AAAgAAABoAGgA4AAAANcKK4tOi 
DiEqMHQ9aQEBAAAAAACIAIgAUgAAAAoAfE8AAAAPcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwAC 
ABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwABABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIA 
cwAEABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwADABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3 
AGIAcwAHAAgAY0qNqOOZ3QEAAAAA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 3. client to server, at 0.114 s (to 0.114 s)

- TYPE `text/xml`; 1 records, data of 404 to 404 bytes, 404 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 404 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Body>
    <Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext">
      <SspiHandshake>oXcwdaADCgEBoloEWE5UTE1TU1AAAwAAAAAAAABYAAAAAAAAAFgAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAAAAAAWAAAADXCiOIKAHxPAAAAD+j6nbwgq7NChZglQjv3dhCjEgQQAQAAAHY0CKYsfhjnAAAAAA==</SspiHandshake>
    </Authenticate>
  </Body>
</Envelope>
```

### 4. server to client, at 0.125 s (to 0.125 s)

- TYPE `application/xml+xpress`; 1 records, data of 251 to 251 bytes, 251 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 251 bytes to 307
- text XML, 307 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oRswGaADCgEAoxIEEAEAAADPBAoCCLVUGQAAAAA= 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.132 s (to 0.132 s)

- TYPE `text/xml`; 1 records, data of 578 to 578 bytes, 578 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 558 bytes of data, 16 bytes of tokens
- not readable as its type says: 558 bytes, the first: f3 ef 4d 9d ee 62 60 fc b4 ae ee fc 30 79 21 d7 07 8e c9 5a 70 df 27 65 e4 ea 1c 7a 1e ae 83 68 36 37 81 8c ad 3c 05 1f b0 44 81 46 b4 05 d0 fa b8 48 6c 7f 67 1d 9f a9 f4 cc 0a 10 a0 65 47 27

### 6. server to client, at 0.133 s (to 0.133 s)

- TYPE `application/xml+xpress`; 1 records, data of 7207 to 7207 bytes, 7207 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- framed: 1 frames, 7187 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 943497042 bytes, 2279010057 compressed, is larger than is read; the first bytes: 52 9f 3c 38 09 ef d6 87 68 af 15 00 7c 53 f3 a6 46 21 0b 11 55 bd e5 45 73 2c b4 b8 f3 7f 8a d9 0f 2f 81 64 23 24 7b de aa ae 1e 8b 62 7f b1 f7

### 7. client to server, at 0.133 s (to 0.133 s)

- TYPE `text/xml`; 1 records, data of 1099 to 1099 bytes, 1099 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 1079 bytes of data, 16 bytes of tokens
- not readable as its type says: 1079 bytes, the first: 64 1f 26 53 6d bd 84 71 82 83 6f 9a ef 9a 58 79 8e ff c5 96 13 30 67 24 4d fc 85 f8 fc 94 b9 8d 0c 2e 4c 4b 69 81 f1 5d 0c 23 1e 8a d5 f9 a2 a4 67 17 8a 04 98 f4 34 48 50 5e 21 76 5c 82 89 ca
- printable runs in it: "4HP^!v\\" "9UZ\\_W"

### 8. server to client, at 0.138 s (to 0.138 s)

- TYPE `application/xml+xpress`; 1 records, data of 288 to 288 bytes, 288 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- framed: 1 frames, 268 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3920747707 bytes, 1059919715 compressed, is larger than is read; the first bytes: bb dc b1 e9 63 17 2d 3f 4f 96 34 79 ca 76 c7 56 f4 e5 99 eb 54 0e 0c e4 f0 39 be 6c 74 41 8b af e7 44 ea 5f c2 2e dd af 37 00 36 2c f4 65 23 0a

### 9. client to server, at 0.138 s (to 0.138 s)

- TYPE `text/xml`; 1 records, data of 1172 to 1172 bytes, 1172 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 1152 bytes of data, 16 bytes of tokens
- not readable as its type says: 1152 bytes, the first: 16 cf 0c 11 3b 72 1b 85 ca 1b a0 cc b4 36 4b 68 6c 69 10 19 85 56 cb e5 25 60 35 e6 c4 7a 26 66 69 17 14 61 7f 59 b1 2a 5e 5c d3 08 9b c8 bb 91 f1 f3 59 4e 74 c6 64 72 cd 6e fb cf c0 df 39 3e
- printable runs in it: ",UQ 0Yl" "'2H?.CAa" "LOrhXur6l" "'BFN+6{1"

### 10. server to client, at 0.139 s (to 0.139 s)

- TYPE `application/xml+xpress`; 1 records, data of 1253 to 1253 bytes, 1253 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- framed: 1 frames, 1233 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 1556185651 bytes, 2610537480 compressed, is larger than is read; the first bytes: 33 82 c1 5c 08 a4 99 9b 3f 2a 85 f0 a5 48 0a 1a f5 0d 60 e6 ff 05 0a 98 c4 47 fe ee e7 96 c0 29 a3 c8 58 bf d5 04 82 76 e0 0e d7 1e a1 16 ae 31

### 11. client to server, at 0.153 s (to 0.153 s)

- TYPE `text/xml`; 1 records, data of 1243 to 1243 bytes, 1243 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 1223 bytes of data, 16 bytes of tokens
- not readable as its type says: 1223 bytes, the first: 74 0b aa e4 1c fd 8e c7 20 89 d1 a2 78 af 3b 47 80 60 b4 78 23 33 9a 14 f1 e2 9c 2d ad 4b c4 2d 3c e1 3c c0 b5 7b 91 28 d8 49 e2 bb 0a f8 cd 13 86 c9 51 28 bf 0c 2c e0 a0 d2 2b e0 3a 1b 1e 39
- printable runs in it: "XS(a{^" "s}U\\p+"

### 12. server to client, at 1.531 s (to 11.232 s)

- TYPE `application/xml+xpress`; 7450 records, data of 1098 to 7288 bytes, 54289382 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1, `` ×7449
- framed: 7450 frames, 54140382 bytes of data, 119200 bytes of tokens
- does not decompress: xmla: a compression block of 1806119347 bytes, 976358722 compressed, is larger than is read; the first bytes: b3 31 a7 6b 42 0d 32 3a 36 5a 2b 15 ec cf cc 43 57 99 1d d6 86 a5 16 a8 81 f9 21 6c eb a9 7d 7a 74 10 4d c5 81 3c c5 a3 a4 45 b6 ea 88 27 1d f6

### 13. client to server, at 11.232 s (to 11.232 s)

- TYPE `text/xml`; 1 records, data of 942 to 942 bytes, 942 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 922 bytes of data, 16 bytes of tokens
- not readable as its type says: 922 bytes, the first: 54 75 07 e1 a2 e5 b1 4a 2f 83 22 e9 44 30 e0 49 9c d7 6c b5 81 88 69 3d e5 98 15 cd 99 d0 1e d3 dc 87 41 89 83 79 23 df 28 be cc 55 45 71 a6 a8 bf 26 1b 5c 3a 3b 34 a3 ca 23 96 99 b0 d7 97 cc

### 14. server to client, at 11.239 s (to 11.239 s)

- TYPE `application/xml+xpress`; 1 records, data of 206 to 206 bytes, 206 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- framed: 1 frames, 186 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3581939619 bytes, 3135832894 compressed, is larger than is read; the first bytes: a3 0f 80 d5 3e 03 e9 ba 9e b5 08 2e 54 d7 34 e0 4c 62 35 8f 12 7f 5e df 79 1f 81 98 05 7e 58 c7 40 57 bc 6a 8a ed 96 35 3e 9c b6 ea cf ce 52 a9
