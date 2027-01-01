# integrity-net48-long

the native provider on net48; scenario reader; database bench; setting 'Protection Level=Pkt Integrity'; statement 1-grid.mdx; more ; exit code 0; server's CPU until a second after the client ended 11.58 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.039 opened: server 16.0.42.209 through MSOLAP
12.080 ExecuteReader returned, 5 columns
13.842 1000000 rows read
13.858 closed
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

### 5. client to server, at 0.003 s (to 0.003 s)

- TYPE `text/xml`; 1 records, data of 684 to 684 bytes, 684 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 664 bytes of data, 16 bytes of tokens
- text XML, 664 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Version xmlns="http://schemas.microsoft.com/analysisservices/2008/engine/100" Sequence="921"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName><Value>DbpropMsmdSubqueries</Value><Value>DbpropMsmdOptimizeResponse</Value><Value>DbpropMsmdActivityID</Value><Value>DbpropMsmdCurrentActivityID</Value><Value>ApplicationContext</Value></PropertyName></RestrictionList></Restrictions><Properties><PropertyList/></Properties></Discover></soap:Body></soap:Envelope>
```

### 6. server to client, at 0.004 s (to 0.004 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- decompresses: 2047 bytes to 7928
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 56 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7928); flushes 0; extensions []; tokens: SQL-NCHAR 69, SQL-NVARCHAR 22, XSD-BOOLEAN 5, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 56, ELEMENT-TOKEN 56, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 7. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- text XML, 845 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><BeginSession xmlns="urn:schemas-microsoft-com:xml-analysis"/><Version xmlns="http://schemas.microsoft.com/analysisservices/2008/engine/100" Sequence="921"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties><PropertyList><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>A8AFC41A-6FB8-46F2-A1DF-67A3AB1DA493</DbpropMsmdActivityID><DbpropMsmdRequestID>EFDD4850-F320-4C5E-9843-08DD23FD9E06</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>A8AFC41A-6FB8-46F2-A1DF-67A3AB1DA493</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 8. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 908 to 908 bytes, 908 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 888 bytes of data, 16 bytes of tokens
- text XML, 888 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="BAC3C77B-5A4C-413E-BA8A-CD5CB75E0E42"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName>Catalog</PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>bench</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>A8AFC41A-6FB8-46F2-A1DF-67A3AB1DA493</DbpropMsmdActivityID><DbpropMsmdRequestID>09B8E48D-04E9-46EA-B1BB-39B3CD5D4F1E</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>A8AFC41A-6FB8-46F2-A1DF-67A3AB1DA493</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 9. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/sx+xpress`; 1 records, data of 474 to 474 bytes, 474 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 454 bytes of data, 16 bytes of tokens
- decompresses: 454 bytes to 937
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 7 elements; name definitions 14, qname definitions 10 (the first at byte 146, the last at byte 839 of 937); flushes 0; extensions []; tokens: SQL-NCHAR 5, QNAMEDEF-TOKEN 10, NAMEDEF-TOKEN 14, ENDATTRIBUTES-TOKEN 4, ATTRIBUTE-TOKEN 5, ENDELEMENT-TOKEN 7, ELEMENT-TOKEN 7, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns:="urn:schemas-microsoft-com:xml-analysis" SessionId="BAC3C77B-5A4C-413E-BA8A-CD5CB75E0E42"/></soap:Header><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

### 10. client to server, at 0.006 s (to 0.006 s)

- TYPE `text/xml`; 1 records, data of 1098 to 1098 bytes, 1098 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1078 bytes of data, 16 bytes of tokens
- text XML, 1078 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="BAC3C77B-5A4C-413E-BA8A-CD5CB75E0E42"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName><Value>ServerName</Value><Value>ProviderVersion</Value><Value>MdpropMdxDdlExtensions</Value><Value>MdpropMdxSubqueries</Value><Value>MdpropMdxDrillFunctions</Value><Value>MdpropMdxNamedSets</Value></PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>bench</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>A8AFC41A-6FB8-46F2-A1DF-67A3AB1DA493</DbpropMsmdActivityID><DbpropMsmdRequestID>FF20947F-1D56-446D-BF46-6735A041BF86</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>A8AFC41A-6FB8-46F2-A1DF-67A3AB1DA493</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 11. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 1917 to 1917 bytes, 1917 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1897 bytes of data, 16 bytes of tokens
- decompresses: 1897 bytes to 7291
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 31 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7291); flushes 0; extensions []; tokens: SQL-NCHAR 69, SQL-NVARCHAR 5, XSD-BOOLEAN 1, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 31, ELEMENT-TOKEN 31, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 12. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 2134 to 2134 bytes, 2134 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2114 bytes of data, 16 bytes of tokens
- decompresses: 2114 bytes to 7972
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 66 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7972); flushes 0; extensions []; tokens: SQL-INT 2, SQL-NCHAR 69, SQL-NVARCHAR 28, XSD-BOOLEAN 6, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 66, ELEMENT-TOKEN 66, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 13. client to server, at 0.010 s (to 0.010 s)

- TYPE `text/xml`; 1 records, data of 1104 to 1104 bytes, 1104 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1084 bytes of data, 16 bytes of tokens
- text XML, 1084 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="BAC3C77B-5A4C-413E-BA8A-CD5CB75E0E42"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement>SELECT {[Measures].[Total Amount], [Measures].[Total Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS
FROM [Model]
</Statement></Command><Properties><PropertyList><Catalog>bench</Catalog><Timeout>30</Timeout><Format>Native</Format><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>2A0B9B20-36E3-4875-AB33-8CEF94D0BAAA</DbpropMsmdActivityID><DbpropMsmdRequestID>070759A3-5ED0-4A53-9A68-B11559B5CF2D</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>2A0B9B20-36E3-4875-AB33-8CEF94D0BAAA</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 14. server to client, at 0.912 s (to 6.620 s)

- TYPE `application/sx+xpress`; 5728 records, data of 4288 to 7288 bytes, 41742636 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×5727
- framed: 5728 frames, 41628076 bytes of data, 91648 bytes of tokens
- decompresses: 41628076 bytes to 176570818
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 16013358 elements; name definitions 71, qname definitions 64 (the first at byte 146, the last at byte 41435500 of 176570818); flushes 0; extensions []; tokens: SQL-MONEY 1000000, SQL-BIGINT 2000000, SQL-NCHAR 3000620, SQL-NVARCHAR 3007774, SQL-DATETIME 2, XSD-UNSIGNEDINT 4002647, QNAMEDEF-TOKEN 64, NAMEDEF-TOKEN 71, COMMENT-TOKEN 1, ENDATTRIBUTES-TOKEN 3000419, ATTRIBUTE-TOKEN 3000743, ENDELEMENT-TOKEN 16013358, ELEMENT-TOKEN 16013358, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:mddataset" xmlns:xsi:="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xs:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:mddataset" elementFormDefault="qualified" xmlns:="urn:schemas-microsoft-com:xml-analysis:mddataset" xmlns:xs:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xs:import namespace="http://schemas.microsoft.com/analysisservices/2003/xmla"/><xs:complexType name="MemberType"><xs:sequence><xs:any namespace="##targetNamespace" minOccurs="0" maxOccurs="unbounded" processContents="skip"/></xs:sequence><xs:attribute name="Hierarchy" type="xs:string"/></xs:complexType><xs:complexType name="PropType"><xs:sequence><xs:element name="Default" minOccurs="0"/></xs:sequence><xs:attribute name="name" type="xs:string" use="required"/><xs:attribute name="type" type="xs:QName"/></xs:complexType><xs:complexType name="TupleType"><xs:sequence><xs:element name="Member" type="MemberType" minOccurs="0" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:complexType name="MembersType"><xs:sequence><xs:element name="Member" type="MemberType" minOccurs="0" maxOccurs="unbounded"/></xs:sequenc …
```

### 15. client to server, at 6.680 s (to 6.680 s)

- TYPE `text/xml`; 1 records, data of 1134 to 1134 bytes, 1134 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1114 bytes of data, 16 bytes of tokens
- text XML, 1114 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="BAC3C77B-5A4C-413E-BA8A-CD5CB75E0E42"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement>SELECT {[Measures].[Total Amount], [Measures].[Total Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS
FROM [Model]
</Statement></Command><Properties><PropertyList><Catalog>bench</Catalog><Timeout>30</Timeout><Content>SchemaData</Content><Format>Tabular</Format><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>2A0B9B20-36E3-4875-AB33-8CEF94D0BAAA</DbpropMsmdActivityID><DbpropMsmdRequestID>5724AFCB-DAEA-4AE2-A554-A38ADBE26B64</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>2A0B9B20-36E3-4875-AB33-8CEF94D0BAAA</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 16. server to client, at 7.691 s (to 12.056 s)

- TYPE `application/sx+xpress`; 2011 records, data of 481 to 7288 bytes, 14649333 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×2010
- framed: 2011 frames, 14609113 bytes of data, 32176 bytes of tokens
- decompresses: 14609113 bytes to 61452676
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 6000023 elements; name definitions 42, qname definitions 34 (the first at byte 146, the last at byte 2673 of 61452676); flushes 0; extensions []; tokens: SQL-MONEY 1000000, SQL-BIGINT 2000000, SQL-NCHAR 36, SQL-NVARCHAR 2000000, QNAMEDEF-TOKEN 34, NAMEDEF-TOKEN 42, ENDATTRIBUTES-TOKEN 17, ATTRIBUTE-TOKEN 36, ENDELEMENT-TOKEN 6000023, ELEMENT-TOKEN 6000023, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi:="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xsd:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:sql:="urn:schemas-microsoft-com:xml-sql" elementFormDefault="qualified"><xsd:element name="root"><xsd:complexType><xsd:sequence minOccurs="0" maxOccurs="unbounded"><xsd:element name="row" type="row"/></xsd:sequence></xsd:complexType></xsd:element><xsd:simpleType name="uuid"><xsd:restriction base="xsd:string"><xsd:pattern value="[0-9a-zA-Z]{8}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{12}"/></xsd:restriction></xsd:simpleType><xsd:complexType name="xmlDocument"><xsd:sequence><xsd:any/></xsd:sequence></xsd:complexType><xsd:complexType name="row"><xsd:sequence><xsd:element sql:field="[bench_fact].[customer].[customer].[MEMBER_CAPTION]" name="C0" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[bench_fact].[day].[day].[MEMBER_CAPTION]" name="C1" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[Measures].[Total Amount]" name="C2" minOccurs="0"/><xsd:element sql:field="[Measures].[Total Quantity]" name="C3" minOccurs="0"/><xsd:element sql:field="[Measures].[Orders]" name="C4" minOccurs="0 …
```

### 17. client to server, at 13.827 s (to 13.836 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- text XML, 402 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><EndSession xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="BAC3C77B-5A4C-413E-BA8A-CD5CB75E0E42"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties/></Execute></soap:Body></soap:Envelope>
```

### 18. server to client, at 13.836 s (to 13.836 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- decompresses: 336 bytes to 712
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 11, qname definitions 7 (the first at byte 146, the last at byte 614 of 712); flushes 0; extensions []; tokens: SQL-NCHAR 3, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 11, ENDATTRIBUTES-TOKEN 3, ATTRIBUTE-TOKEN 3, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```
