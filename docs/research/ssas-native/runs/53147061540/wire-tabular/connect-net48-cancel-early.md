# connect-net48-cancel-early

the native provider on net48; scenario cancel; database bench; setting 'Protection Level=Connect'; statement 1-grid.mdx; more -after 300; exit code 0; server's CPU until a second after the client ended 0.31 s

What the client said:

```
scenario cancel as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.042 opened: server 16.0.42.209 through MSOLAP
0.046 ExecuteReader called
0.362 Cancel called
0.370 Cancel returned
0.373 after 0 rows: System.Data.OleDb.OleDbException: The operation was cancelled by the user.
0.402 connection is Open
0.405 closed
```

## conn-1: 5968 bytes to the server in 8 messages, 8660 bytes to the client in 8 messages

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

- TYPE `text/xml`; 1 records, data of 364 to 364 bytes, 364 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 364 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>(a token of 132 characters, left out)</SspiHandshake></Authenticate></soap:Body></soap:Envelope>
```

### 4. server to client, at 0.002 s (to 0.002 s)

- TYPE `application/sx+xpress`; 1 records, data of 362 to 362 bytes, 362 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 362 bytes to 632
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 10, qname definitions 7 (the first at byte 146, the last at byte 616 of 632); flushes 0; extensions []; tokens: SQL-BINARY 1, SQL-NCHAR 2, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 10, ENDATTRIBUTES-TOKEN 2, ATTRIBUTE-TOKEN 2, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns:="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>(a token of 50 characters, left out)</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.003 s (to 0.003 s)

- TYPE `text/xml`; 1 records, data of 664 to 664 bytes, 664 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 664 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Version xmlns="http://schemas.microsoft.com/analysisservices/2008/engine/100" Sequence="921"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName><Value>DbpropMsmdSubqueries</Value><Value>DbpropMsmdOptimizeResponse</Value><Value>DbpropMsmdActivityID</Value><Value>DbpropMsmdCurrentActivityID</Value><Value>ApplicationContext</Value></PropertyName></RestrictionList></Restrictions><Properties><PropertyList/></Properties></Discover></soap:Body></soap:Envelope>
```

### 6. server to client, at 0.004 s (to 0.004 s)

- TYPE `application/sx+xpress`; 1 records, data of 2047 to 2047 bytes, 2047 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 2047 bytes to 7928
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 56 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7928); flushes 0; extensions []; tokens: SQL-NCHAR 69, SQL-NVARCHAR 22, XSD-BOOLEAN 5, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 56, ELEMENT-TOKEN 56, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 7. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 2 records, data of 389 to 456 bytes, 845 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- text XML, 845 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><BeginSession xmlns="urn:schemas-microsoft-com:xml-analysis"/><Version xmlns="http://schemas.microsoft.com/analysisservices/2008/engine/100" Sequence="921"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties><PropertyList><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>4D6DAEB8-32A5-49D5-B896-F11C04055F3B</DbpropMsmdActivityID><DbpropMsmdRequestID>CED32974-31B4-4C56-ACD8-A92862F69222</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>4D6DAEB8-32A5-49D5-B896-F11C04055F3B</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 8. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 888 to 888 bytes, 888 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 888 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="919DBE85-0A57-45D3-9C79-64439410C61C"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName>Catalog</PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>bench</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>4D6DAEB8-32A5-49D5-B896-F11C04055F3B</DbpropMsmdActivityID><DbpropMsmdRequestID>65911C08-C350-4757-8A77-2B0EE25665B3</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>4D6DAEB8-32A5-49D5-B896-F11C04055F3B</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 9. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/sx+xpress`; 1 records, data of 457 to 457 bytes, 457 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 457 bytes to 937
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 7 elements; name definitions 14, qname definitions 10 (the first at byte 146, the last at byte 839 of 937); flushes 0; extensions []; tokens: SQL-NCHAR 5, QNAMEDEF-TOKEN 10, NAMEDEF-TOKEN 14, ENDATTRIBUTES-TOKEN 4, ATTRIBUTE-TOKEN 5, ENDELEMENT-TOKEN 7, ELEMENT-TOKEN 7, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns:="urn:schemas-microsoft-com:xml-analysis" SessionId="919DBE85-0A57-45D3-9C79-64439410C61C"/></soap:Header><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

### 10. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 1078 to 1078 bytes, 1078 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 1078 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="919DBE85-0A57-45D3-9C79-64439410C61C"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName><Value>ServerName</Value><Value>ProviderVersion</Value><Value>MdpropMdxDdlExtensions</Value><Value>MdpropMdxSubqueries</Value><Value>MdpropMdxDrillFunctions</Value><Value>MdpropMdxNamedSets</Value></PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>bench</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>4D6DAEB8-32A5-49D5-B896-F11C04055F3B</DbpropMsmdActivityID><DbpropMsmdRequestID>A7312893-5144-4818-B151-1BC5F471B5A9</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>4D6DAEB8-32A5-49D5-B896-F11C04055F3B</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 11. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/sx+xpress`; 1 records, data of 1897 to 1897 bytes, 1897 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 1897 bytes to 7291
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 31 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7291); flushes 0; extensions []; tokens: SQL-NCHAR 69, SQL-NVARCHAR 5, XSD-BOOLEAN 1, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 31, ELEMENT-TOKEN 31, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 12. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 2114 to 2114 bytes, 2114 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 2114 bytes to 7972
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 66 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7972); flushes 0; extensions []; tokens: SQL-INT 2, SQL-NCHAR 69, SQL-NVARCHAR 28, XSD-BOOLEAN 6, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 66, ELEMENT-TOKEN 66, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 13. client to server, at 0.024 s (to 0.024 s)

- TYPE `text/xml`; 1 records, data of 1084 to 1084 bytes, 1084 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 1084 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="919DBE85-0A57-45D3-9C79-64439410C61C"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement>SELECT {[Measures].[Total Amount], [Measures].[Total Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS
FROM [Model]
</Statement></Command><Properties><PropertyList><Catalog>bench</Catalog><Timeout>30</Timeout><Format>Native</Format><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>137673A8-70BF-40E4-8A52-BC78A9D1C320</DbpropMsmdActivityID><DbpropMsmdRequestID>EB898204-4D5D-4722-A6CF-9711D032AE44</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>137673A8-70BF-40E4-8A52-BC78A9D1C320</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 14. server to client, at 0.346 s (to 0.346 s)

- TYPE `application/sx+xpress`; 1 records, data of 521 to 521 bytes, 521 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 521 bytes to 894
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 7 elements; name definitions 15, qname definitions 13 (the first at byte 146, the last at byte 889 of 894); flushes 0; extensions []; tokens: SQL-NCHAR 5, SQL-NVARCHAR 2, QNAMEDEF-TOKEN 13, NAMEDEF-TOKEN 15, ENDATTRIBUTES-TOKEN 3, ATTRIBUTE-TOKEN 5, ENDELEMENT-TOKEN 7, ELEMENT-TOKEN 7, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><soap:Fault xmlns:="http://schemas.xmlsoap.org/soap/envelope/"><faultcode>{SQL-NVARCHAR}XMLAnalysisError.0xc11c000a</faultcode><faultstring>{SQL-NVARCHAR}The operation was cancelled by the user.</faultstring><detail><Error ErrorCode="3239837706" Description="The operation was cancelled by the user." Source="Microsoft Analysis Services"/></detail></soap:Fault></soap:Body></soap:Envelope>
```

### 15. client to server, at 0.374 s (to 0.379 s)

- TYPE `text/xml`; 2 records, data of 61 to 341 bytes, 402 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- text XML, 402 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><EndSession xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="919DBE85-0A57-45D3-9C79-64439410C61C"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties/></Execute></soap:Body></soap:Envelope>
```

### 16. server to client, at 0.379 s (to 0.379 s)

- TYPE `application/sx+xpress`; 1 records, data of 336 to 336 bytes, 336 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 336 bytes to 712
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 11, qname definitions 7 (the first at byte 146, the last at byte 614 of 712); flushes 0; extensions []; tokens: SQL-NCHAR 3, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 11, ENDATTRIBUTES-TOKEN 3, ATTRIBUTE-TOKEN 3, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

## conn-2: 1796 bytes to the server in 3 messages, 1228 bytes to the client in 3 messages

### 1. client to server, at 0.000 s (to 0.000 s)

- TYPE `text/xml`; 1 records, data of 414 to 414 bytes, 414 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
- text XML, 414 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>(a token of 182 characters, left out)</SspiHandshake></Authenticate></soap:Body></soap:Envelope>
```

### 2. server to client, at 0.001 s (to 0.001 s)

- TYPE `text/xml`; 1 records, data of 607 to 607 bytes, 607 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
- text XML, 607 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>(a token of 342 characters, left out)</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 3. client to server, at 0.002 s (to 0.002 s)

- TYPE `text/xml`; 1 records, data of 364 to 364 bytes, 364 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `01 00 00 00` ×1
- text XML, 364 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>(a token of 132 characters, left out)</SspiHandshake></Authenticate></soap:Body></soap:Envelope>
```

### 4. server to client, at 0.003 s (to 0.003 s)

- TYPE `text/xml`; 1 records, data of 279 to 279 bytes, 279 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
- text XML, 279 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>(a token of 14 characters, left out)</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.003 s (to 0.003 s)

- TYPE `text/xml`; 2 records, data of 354 to 574 bytes, 928 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `01 00 00 00` ×1, `` ×1
- text XML, 928 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="919DBE85-0A57-45D3-9C79-64439410C61C"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Cancel xmlns="http://schemas.microsoft.com/analysisservices/2003/engine"/></Command><Properties><PropertyList><Catalog>bench</Catalog><Timeout>30</Timeout><Format>Native</Format><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>4D6DAEB8-32A5-49D5-B896-F11C04055F3B</DbpropMsmdActivityID><DbpropMsmdRequestID>28B51403-0571-4426-BA07-41E6DBD25404</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>4D6DAEB8-32A5-49D5-B896-F11C04055F3B</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 6. server to client, at 0.003 s (to 0.003 s)

- TYPE `text/xml`; 1 records, data of 268 to 268 bytes, 268 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
- text XML, 268 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```
