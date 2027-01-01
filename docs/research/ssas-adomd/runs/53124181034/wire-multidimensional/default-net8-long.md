# default-net8-long

runtime net8; scenario reader; database benchmd; setting ''; statement 1-dense.mdx; more ; exit code 0; server's CPU until a second after the client ended 11.52 s

What the client said:

```
scenario reader as runnervm4wwbs\scootreader on .NET 8.0.34, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
2.104 opened: server 16.0.42.209, session one
3.412 ExecuteReader returned, 5 columns
15.087 2000000 rows read
15.096 closed
```

## conn-1: 6016 bytes to the server in 7 messages, 125681200 bytes to the client in 7 messages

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
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oYH2MIHzoAMKAQGhDAYKKwYBBAGCNwICCqKB3QSB2k5UTE1TU1AAAgAAABoAGgA4AAAANcKK4rck 
0AhWKZsSewEBAAAAAACIAIgAUgAAAAoAfE8AAAAPcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwAC 
ABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwABABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIA 
cwAEABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwADABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3 
AGIAcwAHAAgAbPibod2Z3QEAAAAA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 3. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 1 records, data of 404 to 404 bytes, 404 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 404 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Body>
    <Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext">
      <SspiHandshake>oXcwdaADCgEBoloEWE5UTE1TU1AAAwAAAAAAAABYAAAAAAAAAFgAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAAAAAAWAAAADXCiOIKAHxPAAAAD9xRHf5qZoxIZq0gFAtwmGujEgQQAQAAAEpOLJvFhAzZAAAAAA==</SspiHandshake>
    </Authenticate>
  </Body>
</Envelope>
```

### 4. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/xml+xpress`; 1 records, data of 251 to 251 bytes, 251 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 251 bytes to 307
- text XML, 307 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oRswGaADCgEAoxIEEAEAAACOYuKoEeLniwAAAAA= 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.009 s (to 0.009 s)

- TYPE `text/xml`; 1 records, data of 580 to 580 bytes, 580 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 560 bytes of data, 16 bytes of tokens
- not readable as its type says: 560 bytes, the first: db 01 a5 84 07 ca 4c c4 35 fb 23 2f 6e 84 dc 91 29 23 ea 0d 23 ec ba 9e 4b fa 05 e6 f5 af 72 ea a3 dd 1c 0a 7f 27 15 5c 00 f8 cb b3 4a 94 80 9d 9c ea d9 44 16 f2 19 d9 a4 d1 c0 47 3b c3 b5 ab

### 6. server to client, at 0.013 s (to 0.013 s)

- TYPE `application/xml+xpress`; 1 records, data of 7105 to 7105 bytes, 7105 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- framed: 1 frames, 7085 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2723528857 bytes, 2100201587 compressed, is larger than is read; the first bytes: 99 c0 55 a2 73 88 2e 7d 77 ca eb e3 7a 8a cf 36 bb 1a d6 0d d8 98 17 e4 8e f8 3d 75 67 78 5d 28 b8 58 51 f5 a0 d0 89 30 a3 02 94 b7 3b c7 d5 60

### 7. client to server, at 0.013 s (to 0.013 s)

- TYPE `text/xml`; 1 records, data of 1101 to 1101 bytes, 1101 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 1081 bytes of data, 16 bytes of tokens
- not readable as its type says: 1081 bytes, the first: 40 89 95 1e 1d 1f 00 51 c2 e8 58 69 b8 e7 7d 19 8b 3b 1a eb 04 4b 4a 7d 76 63 49 04 e3 99 5a f9 08 79 c4 36 65 15 ad fc 97 f3 70 84 8c e0 0a a5 e7 c4 9b d0 f1 8c 8c 78 91 e4 f1 5d a8 0e 6a f6
- printable runs in it: "KJ}vcI" "V{OG* " "03$]mhl" ".Qe(+<"

### 8. server to client, at 0.016 s (to 0.016 s)

- TYPE `application/xml+xpress`; 1 records, data of 288 to 288 bytes, 288 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- framed: 1 frames, 268 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3027328895 bytes, 3936520745 compressed, is larger than is read; the first bytes: 7f 5f 71 b4 29 8a a2 ea 79 e6 78 72 0d 41 bc 55 5d f8 74 84 df bf d8 b5 ef 0c 0d 2f 3c aa 6b 25 3f aa d3 e0 7c df 3a f0 a6 9f 48 9e 0c a2 82 13

### 9. client to server, at 0.017 s (to 0.017 s)

- TYPE `text/xml`; 1 records, data of 1174 to 1174 bytes, 1174 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 1154 bytes of data, 16 bytes of tokens
- not readable as its type says: 1154 bytes, the first: e5 f3 ac fc 66 6f fa 15 08 02 5b 90 b0 c1 b0 b3 66 04 1d 69 6f 15 34 fb a5 c9 1b 41 5b a3 a6 5b ba 15 30 b1 4a a2 25 fc 6a 36 9f 70 29 42 2f 56 7d 4b f4 76 92 bb b8 94 3e 71 3e a7 92 fb cc cd
- printable runs in it: "p)B/V}K" "P6bs#]"

### 10. server to client, at 0.018 s (to 0.018 s)

- TYPE `application/xml+xpress`; 1 records, data of 1253 to 1253 bytes, 1253 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- framed: 1 frames, 1233 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 3913585144 bytes, 162465646 compressed, is larger than is read; the first bytes: f8 91 44 e9 6e 07 af 09 d8 28 55 97 7e 19 fa e4 e1 5b 4c a0 f7 89 58 9f 9c f4 ca e3 1e a6 d4 57 88 83 03 50 19 08 67 62 8e 53 de e8 6c e9 35 36

### 11. client to server, at 0.033 s (to 0.033 s)

- TYPE `text/xml`; 1 records, data of 1224 to 1224 bytes, 1224 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 1204 bytes of data, 16 bytes of tokens
- not readable as its type says: 1204 bytes, the first: e6 e8 3f de aa 56 1a 06 93 74 5b 66 f1 5d 25 50 62 37 a5 7b 3a 89 88 b6 33 62 49 b4 a2 27 9f da 34 64 6f b5 59 0d 58 3e 1c f2 a5 81 a5 7d 75 5d ef 58 16 f5 1b ba 8d 5d 23 bd 8e de aa dc de d5
- printable runs in it: "ZHXd-n"

### 12. server to client, at 1.326 s (to 12.677 s)

- TYPE `application/xml+xpress`; 17216 records, data of 1742 to 7288 bytes, 125464634 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1, `` ×17215
- framed: 17216 frames, 125120314 bytes of data, 275456 bytes of tokens
- does not decompress: xmla: a compression block of 4181974437 bytes, 2229734494 compressed, is larger than is read; the first bytes: a5 dd 43 f9 5e 0c e7 84 91 1d 5a 93 da b1 e5 76 2e c2 d4 dc 0c da 00 cd 82 d9 61 58 8c fa 24 1c 71 df a2 95 5c f5 93 5b e0 4e c6 3b 74 b9 86 09

### 13. client to server, at 13.004 s (to 13.004 s)

- TYPE `text/xml`; 1 records, data of 944 to 944 bytes, 944 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- framed: 1 frames, 924 bytes of data, 16 bytes of tokens
- not readable as its type says: 924 bytes, the first: 1c 72 33 5e b3 ba 1b 41 8b 92 6f 54 80 ae 37 f3 5a af 69 b9 41 d1 ed 3b 80 11 25 45 76 7d 06 18 5d 15 b7 3d 16 19 40 a2 4a ff eb cd 53 ff f0 05 be 75 30 ef 99 11 d0 76 28 48 68 e2 c3 e3 49 f9
- printable runs in it: "igEjlc"

### 14. server to client, at 13.012 s (to 13.012 s)

- TYPE `application/xml+xpress`; 1 records, data of 206 to 206 bytes, 206 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- framed: 1 frames, 186 bytes of data, 16 bytes of tokens
- does not decompress: xmla: a compression block of 2750640217 bytes, 120759427 compressed, is larger than is read; the first bytes: 59 70 f3 a3 83 a4 32 07 21 0c 2c fe 17 08 f8 dc ff fa 77 8b 71 8d 4b b4 7e 1e 1a 8d 6c 29 84 4c 2d 95 cd 6d 03 84 2d 97 26 c9 0d 77 7b a7 6c 9d
