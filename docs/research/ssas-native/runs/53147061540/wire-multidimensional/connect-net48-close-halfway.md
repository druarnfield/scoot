# connect-net48-close-halfway

the native provider on net48; scenario close-halfway; database benchmd; setting 'Protection Level=Connect'; statement 1-dense.mdx; more ; exit code 0; server's CPU until a second after the client ended 24.95 s

What the client said:

```
scenario close-halfway as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.059 opened: server 16.0.42.209 through MSOLAP
31.163 1000 rows read, closing the reader
31.190 reader closed
31.196 closed
```

## conn-1: 7076 bytes to the server in 9 messages, 105171584 bytes to the client in 9 messages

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

- TYPE `text/xml`; 1 records, data of 364 to 364 bytes, 364 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 364 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><SspiHandshake>(a token of 132 characters, left out)</SspiHandshake></Authenticate></soap:Body></soap:Envelope>
```

### 4. server to client, at 0.004 s (to 0.004 s)

- TYPE `application/sx+xpress`; 1 records, data of 362 to 362 bytes, 362 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 362 bytes to 632
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 10, qname definitions 7 (the first at byte 146, the last at byte 616 of 632); flushes 0; extensions []; tokens: SQL-BINARY 1, SQL-NCHAR 2, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 10, ENDATTRIBUTES-TOKEN 2, ATTRIBUTE-TOKEN 2, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns:="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>(a token of 50 characters, left out)</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 664 to 664 bytes, 664 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 664 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Version xmlns="http://schemas.microsoft.com/analysisservices/2008/engine/100" Sequence="921"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName><Value>DbpropMsmdSubqueries</Value><Value>DbpropMsmdOptimizeResponse</Value><Value>DbpropMsmdActivityID</Value><Value>DbpropMsmdCurrentActivityID</Value><Value>ApplicationContext</Value></PropertyName></RestrictionList></Restrictions><Properties><PropertyList/></Properties></Discover></soap:Body></soap:Envelope>
```

### 6. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 2047 to 2047 bytes, 2047 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 2047 bytes to 7928
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 56 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7928); flushes 0; extensions []; tokens: SQL-NCHAR 69, SQL-NVARCHAR 22, XSD-BOOLEAN 5, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 56, ELEMENT-TOKEN 56, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 7. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 2 records, data of 389 to 456 bytes, 845 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- text XML, 845 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><BeginSession xmlns="urn:schemas-microsoft-com:xml-analysis"/><Version xmlns="http://schemas.microsoft.com/analysisservices/2008/engine/100" Sequence="921"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties><PropertyList><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>7BB67E7A-4F9D-4CF5-81DA-CE1A90CFD5AB</DbpropMsmdActivityID><DbpropMsmdRequestID>EE4457DE-CED8-44D8-8140-0329BA015B1F</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>7BB67E7A-4F9D-4CF5-81DA-CE1A90CFD5AB</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 8. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/sx+xpress`; 1 records, data of 456 to 456 bytes, 456 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 456 bytes to 937
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 7 elements; name definitions 14, qname definitions 10 (the first at byte 146, the last at byte 839 of 937); flushes 0; extensions []; tokens: SQL-NCHAR 5, QNAMEDEF-TOKEN 10, NAMEDEF-TOKEN 14, ENDATTRIBUTES-TOKEN 4, ATTRIBUTE-TOKEN 5, ENDELEMENT-TOKEN 7, ELEMENT-TOKEN 7, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns:="urn:schemas-microsoft-com:xml-analysis" SessionId="C448E9B7-0A39-4659-AFD0-5BA56F9860E3"/></soap:Header><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

### 9. client to server, at 0.008 s (to 0.008 s)

- TYPE `text/xml`; 1 records, data of 890 to 890 bytes, 890 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 890 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="C448E9B7-0A39-4659-AFD0-5BA56F9860E3"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName>Catalog</PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>benchmd</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>7BB67E7A-4F9D-4CF5-81DA-CE1A90CFD5AB</DbpropMsmdActivityID><DbpropMsmdRequestID>812C5C2A-5FB7-44CF-92B2-AAEF9EB9BF9F</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>7BB67E7A-4F9D-4CF5-81DA-CE1A90CFD5AB</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 10. server to client, at 0.008 s (to 0.008 s)

- TYPE `application/sx+xpress`; 1 records, data of 1900 to 1900 bytes, 1900 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 1900 bytes to 7295
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 31 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7295); flushes 0; extensions []; tokens: SQL-NCHAR 69, SQL-NVARCHAR 5, XSD-BOOLEAN 1, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 31, ELEMENT-TOKEN 31, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 11. client to server, at 0.008 s (to 0.008 s)

- TYPE `text/xml`; 1 records, data of 1080 to 1080 bytes, 1080 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 1080 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="C448E9B7-0A39-4659-AFD0-5BA56F9860E3"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName><Value>ServerName</Value><Value>ProviderVersion</Value><Value>MdpropMdxDdlExtensions</Value><Value>MdpropMdxSubqueries</Value><Value>MdpropMdxDrillFunctions</Value><Value>MdpropMdxNamedSets</Value></PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>benchmd</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>7BB67E7A-4F9D-4CF5-81DA-CE1A90CFD5AB</DbpropMsmdActivityID><DbpropMsmdRequestID>1E506F7E-B44D-4602-BCC0-04010D9334D7</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>7BB67E7A-4F9D-4CF5-81DA-CE1A90CFD5AB</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 12. server to client, at 0.009 s (to 0.009 s)

- TYPE `application/sx+xpress`; 1 records, data of 2126 to 2126 bytes, 2126 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 2126 bytes to 7988
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 66 elements; name definitions 71, qname definitions 63 (the first at byte 146, the last at byte 7187 of 7988); flushes 0; extensions []; tokens: SQL-INT 2, SQL-NCHAR 69, SQL-NVARCHAR 28, XSD-BOOLEAN 6, QNAMEDEF-TOKEN 63, NAMEDEF-TOKEN 71, ENDATTRIBUTES-TOKEN 18, ATTRIBUTE-TOKEN 69, ENDELEMENT-TOKEN 66, ELEMENT-TOKEN 66, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns:="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2:="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2:="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100:="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100:="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200:="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200:="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300:="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300:="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400:="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400:="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410:="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410:="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500:="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500:="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600:="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600:="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700:="http://schemas.microsoft.com/analysis …
```

### 13. client to server, at 0.030 s (to 0.030 s)

- TYPE `text/xml`; 1 records, data of 1065 to 1065 bytes, 1065 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 1065 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="C448E9B7-0A39-4659-AFD0-5BA56F9860E3"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement>SELECT {[Measures].[Amount], [Measures].[Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Day].[Day].[Day].MEMBERS ON ROWS
FROM [Bench]
</Statement></Command><Properties><PropertyList><Catalog>benchmd</Catalog><Timeout>30</Timeout><Format>Native</Format><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>C7C2A536-8E26-41A8-A8DB-2E1E72D7E601</DbpropMsmdActivityID><DbpropMsmdRequestID>82ECB93A-7484-47F7-89A2-F380AB5E4A57</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>C7C2A536-8E26-41A8-A8DB-2E1E72D7E601</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 14. server to client, at 1.729 s (to 21.245 s)

- TYPE `application/sx+xpress`; 10528 records, data of 6114 to 7288 bytes, 76726862 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×10527
- decompresses: 76726862 bytes to 337911937
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 32100683 elements; name definitions 71, qname definitions 64 (the first at byte 146, the last at byte 85175801 of 337911937); flushes 0; extensions []; tokens: SQL-INT 4000000, SQL-MONEY 2000000, SQL-NCHAR 6000080, SQL-NVARCHAR 6060439, SQL-DATETIME 2, XSD-UNSIGNEDINT 8020112, QNAMEDEF-TOKEN 64, NAMEDEF-TOKEN 71, COMMENT-TOKEN 1, ENDATTRIBUTES-TOKEN 6000104, ATTRIBUTE-TOKEN 6000203, ENDELEMENT-TOKEN 32100683, ELEMENT-TOKEN 32100683, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:mddataset" xmlns:xsi:="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xs:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:mddataset" elementFormDefault="qualified" xmlns:="urn:schemas-microsoft-com:xml-analysis:mddataset" xmlns:xs:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xs:import namespace="http://schemas.microsoft.com/analysisservices/2003/xmla"/><xs:complexType name="MemberType"><xs:sequence><xs:any namespace="##targetNamespace" minOccurs="0" maxOccurs="unbounded" processContents="skip"/></xs:sequence><xs:attribute name="Hierarchy" type="xs:string"/></xs:complexType><xs:complexType name="PropType"><xs:sequence><xs:element name="Default" minOccurs="0"/></xs:sequence><xs:attribute name="name" type="xs:string" use="required"/><xs:attribute name="type" type="xs:QName"/></xs:complexType><xs:complexType name="TupleType"><xs:sequence><xs:element name="Member" type="MemberType" minOccurs="0" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:complexType name="MembersType"><xs:sequence><xs:element name="Member" type="MemberType" minOccurs="0" maxOccurs="unbounded"/></xs:sequenc …
```

### 15. client to server, at 22.275 s (to 22.275 s)

- TYPE `text/xml`; 1 records, data of 1095 to 1095 bytes, 1095 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 1095 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="C448E9B7-0A39-4659-AFD0-5BA56F9860E3"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement>SELECT {[Measures].[Amount], [Measures].[Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Day].[Day].[Day].MEMBERS ON ROWS
FROM [Bench]
</Statement></Command><Properties><PropertyList><Catalog>benchmd</Catalog><Timeout>30</Timeout><Content>SchemaData</Content><Format>Tabular</Format><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>C7C2A536-8E26-41A8-A8DB-2E1E72D7E601</DbpropMsmdActivityID><DbpropMsmdRequestID>EC3FB6EF-D6D6-4B25-A998-78DA1827B461</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>C7C2A536-8E26-41A8-A8DB-2E1E72D7E601</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 16. server to client, at 24.271 s (to 31.028 s)

- TYPE `application/sx+xpress`; 3879 records, data of 839 to 7288 bytes, 28263675 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1, `` ×3878
- decompresses: 28263675 bytes to 107380634
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 12000023 elements; name definitions 42, qname definitions 34 (the first at byte 146, the last at byte 2631 of 107380634); flushes 0; extensions []; tokens: SQL-INT 4000000, SQL-MONEY 2000000, SQL-NCHAR 36, SQL-NVARCHAR 4000000, QNAMEDEF-TOKEN 34, NAMEDEF-TOKEN 42, ENDATTRIBUTES-TOKEN 17, ATTRIBUTE-TOKEN 36, ENDELEMENT-TOKEN 12000023, ELEMENT-TOKEN 12000023, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi:="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xsd:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:sql:="urn:schemas-microsoft-com:xml-sql" elementFormDefault="qualified"><xsd:element name="root"><xsd:complexType><xsd:sequence minOccurs="0" maxOccurs="unbounded"><xsd:element name="row" type="row"/></xsd:sequence></xsd:complexType></xsd:element><xsd:simpleType name="uuid"><xsd:restriction base="xsd:string"><xsd:pattern value="[0-9a-zA-Z]{8}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{12}"/></xsd:restriction></xsd:simpleType><xsd:complexType name="xmlDocument"><xsd:sequence><xsd:any/></xsd:sequence></xsd:complexType><xsd:complexType name="row"><xsd:sequence><xsd:element sql:field="[Customer].[Customer].[Customer].[MEMBER_CAPTION]" name="C0" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[Day].[Day].[Day].[MEMBER_CAPTION]" name="C1" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[Measures].[Amount]" name="C2" minOccurs="0"/><xsd:element sql:field="[Measures].[Quantity]" name="C3" minOccurs="0"/><xsd:element sql:field="[Measures].[Orders]" name="C4" minOccurs="0"/></xsd:sequence></x …
```

### 17. client to server, at 31.165 s (to 31.165 s)

- TYPE `text/xml`; 2 records, data of 61 to 341 bytes, 402 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- text XML, 402 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><EndSession xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="C448E9B7-0A39-4659-AFD0-5BA56F9860E3"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties/></Execute></soap:Body></soap:Envelope>
```

### 18. server to client, at 31.165 s (to 31.165 s)

- TYPE `application/sx+xpress`; 1 records, data of 336 to 336 bytes, 336 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 336 bytes to 712
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 11, qname definitions 7 (the first at byte 146, the last at byte 614 of 712); flushes 0; extensions []; tokens: SQL-NCHAR 3, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 11, ENDATTRIBUTES-TOKEN 3, ATTRIBUTE-TOKEN 3, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```
