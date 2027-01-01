# integrity-net48-long

the native provider on net48; scenario reader; database benchmd; setting 'Protection Level=Pkt Integrity'; statement 1-dense.mdx; more ; exit code 0; server's CPU until a second after the client ended 23.58 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.055 opened: server 16.0.42.209 through MSOLAP
30.005 ExecuteReader returned, 5 columns
35.555 2000000 rows read
35.581 closed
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
- text XML, 664 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Version xmlns="http://schemas.microsoft.com/analysisservices/2008/engine/100" Sequence="921"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName><Value>DbpropMsmdSubqueries</Value><Value>DbpropMsmdOptimizeResponse</Value><Value>DbpropMsmdActivityID</Value><Value>DbpropMsmdCurrentActivityID</Value><Value>ApplicationContext</Value></PropertyName></RestrictionList></Restrictions><Properties><PropertyList/></Properties></Discover></soap:Body></soap:Envelope>
```

### 6. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/sx+xpress`; 1 records, data of 2067 to 2067 bytes, 2067 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2047 bytes of data, 16 bytes of tokens
- decompresses: 2047 bytes to 7928
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 56 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7928); flushes 0; extensions []; tokens: SQL-NCHAR 69, SQL-NVARCHAR 22, XSD-BOOLEAN 5, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 56, ELEMENT-TOKEN 56, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 7. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 2 records, data of 409 to 476 bytes, 885 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 845 bytes of data, 32 bytes of tokens
- text XML, 845 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><BeginSession xmlns="urn:schemas-microsoft-com:xml-analysis"/><Version xmlns="http://schemas.microsoft.com/analysisservices/2008/engine/100" Sequence="921"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties><PropertyList><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>CCC49E60-E06C-45EE-8F68-6770F8C0B8E1</DbpropMsmdActivityID><DbpropMsmdRequestID>40EC530C-94B0-4318-9EBD-2707B0213518</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>CCC49E60-E06C-45EE-8F68-6770F8C0B8E1</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 8. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 476 to 476 bytes, 476 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 456 bytes of data, 16 bytes of tokens
- decompresses: 456 bytes to 937
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 7 elements; name definitions 14, qname definitions 10 (the first at byte 146, the last at byte 839 of 937); flushes 0; extensions []; tokens: SQL-NCHAR 5, QNAMEDEF-TOKEN 10, NAMEDEF-TOKEN 14, ENDATTRIBUTES-TOKEN 4, ATTRIBUTE-TOKEN 5, ENDELEMENT-TOKEN 7, ELEMENT-TOKEN 7, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns:="urn:schemas-microsoft-com:xml-analysis" SessionId="7FBBAD0F-C86E-4925-8E46-512E37957342"/></soap:Header><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

### 9. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 1 records, data of 910 to 910 bytes, 910 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 890 bytes of data, 16 bytes of tokens
- text XML, 890 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="7FBBAD0F-C86E-4925-8E46-512E37957342"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName>Catalog</PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>benchmd</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>CCC49E60-E06C-45EE-8F68-6770F8C0B8E1</DbpropMsmdActivityID><DbpropMsmdRequestID>F5D49FAA-3912-4CF8-B301-F3D802AEED06</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>CCC49E60-E06C-45EE-8F68-6770F8C0B8E1</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 10. client to server, at 0.008 s (to 0.008 s)

- TYPE `text/xml`; 1 records, data of 1100 to 1100 bytes, 1100 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1080 bytes of data, 16 bytes of tokens
- text XML, 1080 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="7FBBAD0F-C86E-4925-8E46-512E37957342"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName><Value>ServerName</Value><Value>ProviderVersion</Value><Value>MdpropMdxDdlExtensions</Value><Value>MdpropMdxSubqueries</Value><Value>MdpropMdxDrillFunctions</Value><Value>MdpropMdxNamedSets</Value></PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>benchmd</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>CCC49E60-E06C-45EE-8F68-6770F8C0B8E1</DbpropMsmdActivityID><DbpropMsmdRequestID>5EBEA95C-7B69-4CE5-BF05-2C63A4CCEA7C</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>CCC49E60-E06C-45EE-8F68-6770F8C0B8E1</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 11. server to client, at 0.008 s (to 0.008 s)

- TYPE `application/sx+xpress`; 1 records, data of 1920 to 1920 bytes, 1920 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 1900 bytes of data, 16 bytes of tokens
- decompresses: 1900 bytes to 7295
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 31 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7295); flushes 0; extensions []; tokens: SQL-NCHAR 69, SQL-NVARCHAR 5, XSD-BOOLEAN 1, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 31, ELEMENT-TOKEN 31, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 12. server to client, at 0.009 s (to 0.009 s)

- TYPE `application/sx+xpress`; 1 records, data of 2146 to 2146 bytes, 2146 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 2126 bytes of data, 16 bytes of tokens
- decompresses: 2126 bytes to 7988
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 66 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7988); flushes 0; extensions []; tokens: SQL-INT 2, SQL-NCHAR 69, SQL-NVARCHAR 28, XSD-BOOLEAN 6, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 66, ELEMENT-TOKEN 66, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 13. client to server, at 0.018 s (to 0.018 s)

- TYPE `text/xml`; 1 records, data of 1085 to 1085 bytes, 1085 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1065 bytes of data, 16 bytes of tokens
- text XML, 1065 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="7FBBAD0F-C86E-4925-8E46-512E37957342"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement>SELECT {[Measures].[Amount], [Measures].[Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Day].[Day].[Day].MEMBERS ON ROWS
FROM [Bench]
</Statement></Command><Properties><PropertyList><Catalog>benchmd</Catalog><Timeout>30</Timeout><Format>Native</Format><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>B18936B7-85B9-40B7-83B9-AE39FACE7C01</DbpropMsmdActivityID><DbpropMsmdRequestID>131F644A-9424-4153-B6CA-FA6C2491FA7D</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>B18936B7-85B9-40B7-83B9-AE39FACE7C01</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 14. server to client, at 1.707 s (to 19.708 s)

- TYPE `application/sx+xpress`; 10557 records, data of 5902 to 7288 bytes, 76938002 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×10556
- framed: 10557 frames, 76726862 bytes of data, 168912 bytes of tokens
- decompresses: 76726862 bytes to 337911937
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 32100683 elements; name definitions 71, qname definitions 64 (the first at byte 146, the last at byte 85175801 of 337911937); flushes 0; extensions []; tokens: SQL-INT 4000000, SQL-MONEY 2000000, SQL-NCHAR 6000080, SQL-NVARCHAR 6060439, SQL-DATETIME 2, XSD-UNSIGNEDINT 8020112, QNAMEDEF-TOKEN 64, NAMEDEF-TOKEN 71, COMMENT-TOKEN 1, ENDATTRIBUTES-TOKEN 6000104, ATTRIBUTE-TOKEN 6000203, ENDELEMENT-TOKEN 32100683, ELEMENT-TOKEN 32100683, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:mddataset" xmlns:xsi:="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xs:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:mddataset" elementFormDefault="qualified" xmlns:="urn:schemas-microsoft-com:xml-analysis:mddataset" xmlns:xs:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xs:import namespace="http://schemas.microsoft.com/analysisservices/2003/xmla"/><xs:complexType name="MemberType"><xs:sequence><xs:any namespace="##targetNamespace" minOccurs="0" maxOccurs="unbounded" processContents="skip"/></xs:sequence><xs:attribute name="Hierarchy" type="xs:string"/></xs:complexType><xs:complexType name="PropType"><xs:sequence><xs:element name="Default" minOccurs="0"/></xs:sequence><xs:attribute name="name" type="xs:string" use="required"/><xs:attribute name="type" type="xs:QName"/></xs:complexType><xs:complexType name="TupleType"><xs:sequence><xs:element name="Member" type="MemberType" minOccurs="0" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:complexType name="MembersType"><xs:sequence><xs:element name="Member" type="MemberType" minOccurs="0" maxOccurs="unbounded"/></xs:sequenc …
```

### 15. client to server, at 20.995 s (to 20.995 s)

- TYPE `text/xml`; 1 records, data of 1115 to 1115 bytes, 1115 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- framed: 1 frames, 1095 bytes of data, 16 bytes of tokens
- text XML, 1095 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="7FBBAD0F-C86E-4925-8E46-512E37957342"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement>SELECT {[Measures].[Amount], [Measures].[Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Day].[Day].[Day].MEMBERS ON ROWS
FROM [Bench]
</Statement></Command><Properties><PropertyList><Catalog>benchmd</Catalog><Timeout>30</Timeout><Content>SchemaData</Content><Format>Tabular</Format><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>B18936B7-85B9-40B7-83B9-AE39FACE7C01</DbpropMsmdActivityID><DbpropMsmdRequestID>C3970498-C696-4146-B3F3-821C313A0813</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>B18936B7-85B9-40B7-83B9-AE39FACE7C01</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 16. server to client, at 23.013 s (to 29.860 s)

- TYPE `application/sx+xpress`; 3889 records, data of 5739 to 7288 bytes, 28341455 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×3888
- framed: 3889 frames, 28263675 bytes of data, 62224 bytes of tokens
- decompresses: 28263675 bytes to 107380634
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 12000023 elements; name definitions 42, qname definitions 34 (the first at byte 146, the last at byte 2631 of 107380634); flushes 0; extensions []; tokens: SQL-INT 4000000, SQL-MONEY 2000000, SQL-NCHAR 36, SQL-NVARCHAR 4000000, QNAMEDEF-TOKEN 34, NAMEDEF-TOKEN 42, ENDATTRIBUTES-TOKEN 17, ATTRIBUTE-TOKEN 36, ENDELEMENT-TOKEN 12000023, ELEMENT-TOKEN 12000023, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi:="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xsd:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:sql:="urn:schemas-microsoft-com:xml-sql" elementFormDefault="qualified"><xsd:element name="root"><xsd:complexType><xsd:sequence minOccurs="0" maxOccurs="unbounded"><xsd:element name="row" type="row"/></xsd:sequence></xsd:complexType></xsd:element><xsd:simpleType name="uuid"><xsd:restriction base="xsd:string"><xsd:pattern value="[0-9a-zA-Z]{8}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{12}"/></xsd:restriction></xsd:simpleType><xsd:complexType name="xmlDocument"><xsd:sequence><xsd:any/></xsd:sequence></xsd:complexType><xsd:complexType name="row"><xsd:sequence><xsd:element sql:field="[Customer].[Customer].[Customer].[MEMBER_CAPTION]" name="C0" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[Day].[Day].[Day].[MEMBER_CAPTION]" name="C1" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[Measures].[Amount]" name="C2" minOccurs="0"/><xsd:element sql:field="[Measures].[Quantity]" name="C3" minOccurs="0"/><xsd:element sql:field="[Measures].[Orders]" name="C4" minOccurs="0"/></xsd:sequence></x …
```

### 17. client to server, at 35.536 s (to 35.550 s)

- TYPE `text/xml`; 2 records, data of 81 to 361 bytes, 442 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- framed: 2 frames, 402 bytes of data, 32 bytes of tokens
- text XML, 402 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><EndSession xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="7FBBAD0F-C86E-4925-8E46-512E37957342"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties/></Execute></soap:Body></soap:Envelope>
```

### 18. server to client, at 35.550 s (to 35.550 s)

- TYPE `application/sx+xpress`; 1 records, data of 356 to 356 bytes, 356 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- framed: 1 frames, 336 bytes of data, 16 bytes of tokens
- decompresses: 336 bytes to 712
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 11, qname definitions 7 (the first at byte 146, the last at byte 614 of 712); flushes 0; extensions []; tokens: SQL-NCHAR 3, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 11, ENDATTRIBUTES-TOKEN 3, ATTRIBUTE-TOKEN 3, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```
