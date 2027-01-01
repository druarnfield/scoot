# connect-net48-dax-types

the native provider on net48; scenario reader; database scoot; setting 'Protection Level=Connect'; statement dax-types.statement; more ; exit code 0; server's CPU until a second after the client ended 0.02 s

What the client said:

```
scenario reader as the-runner\scootreader on .NET Framework 4.8.9366.0, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
0.038 opened: server 16.0.42.209 through MSOLAP
0.045 ExecuteReader returned, 44 columns
0.048 1 rows read
0.051 closed
```

## conn-1: 7176 bytes to the server in 8 messages, 10528 bytes to the client in 8 messages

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
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><BeginSession xmlns="urn:schemas-microsoft-com:xml-analysis"/><Version xmlns="http://schemas.microsoft.com/analysisservices/2008/engine/100" Sequence="921"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties><PropertyList><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>022155C9-8EA2-4F3A-9184-A8B5137AEE89</DbpropMsmdActivityID><DbpropMsmdRequestID>1A9FF35B-E7AC-49EF-BF11-84FD2E0B9DB8</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>022155C9-8EA2-4F3A-9184-A8B5137AEE89</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 8. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 888 to 888 bytes, 888 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 888 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="3B340A75-FF3E-4D7D-BD69-CF44A3D980D7"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName>Catalog</PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>scoot</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>022155C9-8EA2-4F3A-9184-A8B5137AEE89</DbpropMsmdActivityID><DbpropMsmdRequestID>475B4673-F985-4C98-A5D4-FA1AFEC4606D</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>022155C9-8EA2-4F3A-9184-A8B5137AEE89</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 9. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/sx+xpress`; 1 records, data of 456 to 456 bytes, 456 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 456 bytes to 937
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 7 elements; name definitions 14, qname definitions 10 (the first at byte 146, the last at byte 839 of 937); flushes 0; extensions []; tokens: SQL-NCHAR 5, QNAMEDEF-TOKEN 10, NAMEDEF-TOKEN 14, ENDATTRIBUTES-TOKEN 4, ATTRIBUTE-TOKEN 5, ENDELEMENT-TOKEN 7, ELEMENT-TOKEN 7, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns:="urn:schemas-microsoft-com:xml-analysis" SessionId="3B340A75-FF3E-4D7D-BD69-CF44A3D980D7"/></soap:Header><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

### 10. client to server, at 0.006 s (to 0.006 s)

- TYPE `text/xml`; 1 records, data of 1078 to 1078 bytes, 1078 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 1078 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="3B340A75-FF3E-4D7D-BD69-CF44A3D980D7"/></soap:Header><soap:Body><Discover xmlns="urn:schemas-microsoft-com:xml-analysis"><RequestType>DISCOVER_PROPERTIES</RequestType><Restrictions><RestrictionList><PropertyName><Value>ServerName</Value><Value>ProviderVersion</Value><Value>MdpropMdxDdlExtensions</Value><Value>MdpropMdxSubqueries</Value><Value>MdpropMdxDrillFunctions</Value><Value>MdpropMdxNamedSets</Value></PropertyName></RestrictionList></Restrictions><Properties><PropertyList><Catalog>scoot</Catalog><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>022155C9-8EA2-4F3A-9184-A8B5137AEE89</DbpropMsmdActivityID><DbpropMsmdRequestID>67C6B79B-B578-4031-B140-6E14652B8198</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>022155C9-8EA2-4F3A-9184-A8B5137AEE89</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Discover></soap:Body></soap:Envelope>
```

### 11. server to client, at 0.006 s (to 0.006 s)

- TYPE `application/sx+xpress`; 1 records, data of 1896 to 1896 bytes, 1896 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 1896 bytes to 7291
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

### 13. client to server, at 0.020 s (to 0.020 s)

- TYPE `text/xml`; 1 records, data of 2289 to 2289 bytes, 2289 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1
- text XML, 2289 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="3B340A75-FF3E-4D7D-BD69-CF44A3D980D7"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement>EVALUATE ROW("i_zero", 0,
  "i_one", 1,
  "i_minus", -1,
  "i_max", 9223372036854775807,
  "i_min", -9223372036854775807 - 1,
  "i_2p53", 9007199254740993,
  "i_2p31", 2147483648,
  "d_tenth", 0.1,
  "d_sum", 0.1 + 0.2,
  "d_third", DIVIDE(1, 3),
  "d_huge", 1.5e300,
  "d_max", 1.7976931348623157e308,
  "d_16m", 16777217 * 1.0,
  "d_eps", 1 + 1 / 4503599627370496,
  "c_four", CURRENCY(1234.5678),
  "c_small", CURRENCY(0.0001),
  "c_neg", CURRENCY(-1234.5678),
  "c_big", CURRENCY(900000000000000) + CURRENCY(0.5807),
  "c_eight", CURRENCY(1.23456789),
  "c_third", CURRENCY(1) / 3,
  "t_date", DATE(2024, 2, 29),
  "t_time", DATE(2024, 2, 29) + TIME(13, 14, 15),
  "t_ms1", DATE(2024, 1, 1) + 1 / 86400000,
  "t_ms2", DATE(2024, 1, 1) + 2 / 86400000,
  "t_ms5", DATE(2024, 1, 1) + 5 / 86400000,
  "t_ms789", DATE(2024, 1, 1) + 45296789 / 86400000,
  "t_ms999", DATE(2024, 1, 1) + 86399999 / 86400000,
  "t_1899", DATE(1899, 12, 31),
  "t_1900", DATE(1900, 3, 1),
  "t_9999", DATE(9999, 12, 31),
  "b_true", TRUE(),
  "b_false", FALSE(),
  "s_empty", "",
  "s_space", " ",
  "s_pad", "  a  ",
  "s_xml", "&lt;&amp;&gt;""'",
  "s_white", "a" &amp; UNICHAR(9) &amp; "b" &amp; UNICHAR(10) &amp; "c" &amp; UNICHAR(13) &amp; "d",
  "s_latin", "héllo wörld",
  "s_cjk", "日本語",
  "s_astral", "😀",
  "s_comb", "e" &amp; UNICHAR(769),
  "s_127", REPT("a", 127),
  "s_128", REPT("a", 128),
  "blank", BLANK())</Statement></Command><Properties><PropertyList><Catalog>scoot</Catalog><Timeout>30</Timeout><Format>Native</Format><DbpropMsmdFlattened2>false</DbpropMsmdFlattened2><DbpropMsmdOptimizeResponse>9</DbpropMsmdOptimizeResponse><DbpropMsmdActivityID>2987C7A8-CB7D-4D00-8A7B-1E089BA75897</DbpropMsmdActivityID><DbpropMsmdRequestID>32FB8F9A-24B7-4258-90ED-95488DC2F66A</DbpropMsmdRequestID><DbpropMsmdCurrentActivityID>2987C7A8-CB7D-4D00-8A7B-1E089BA75897</DbpropMsmdCurrentActivityID><LocaleIdentifier>1033</LocaleIdentifier></PropertyList></Properties></Execute></soap:Body></soap:Envelope>
```

### 14. server to client, at 0.024 s (to 0.024 s)

- TYPE `application/sx+xpress`; 1 records, data of 2397 to 2397 bytes, 2397 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 2397 bytes to 6513
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 106 elements; name definitions 81, qname definitions 73 (the first at byte 146, the last at byte 5501 of 6513); flushes 0; extensions []; tokens: SQL-FLOAT 7, SQL-MONEY 6, SQL-BIGINT 7, SQL-NCHAR 195, SQL-NVARCHAR 10, SQL-DATETIME 10, XSD-BOOLEAN 2, QNAMEDEF-TOKEN 73, NAMEDEF-TOKEN 81, ENDATTRIBUTES-TOKEN 56, ATTRIBUTE-TOKEN 195, ENDELEMENT-TOKEN 106, ELEMENT-TOKEN 106, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi:="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd:="http://www.w3.org/2001/XMLSchema" xmlns:msxmla:="http://schemas.microsoft.com/analysisservices/2003/xmla"><xsd:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:sql:="urn:schemas-microsoft-com:xml-sql" elementFormDefault="qualified"><xsd:element name="root"><xsd:complexType><xsd:sequence minOccurs="0" maxOccurs="unbounded"><xsd:element name="row" type="row"/></xsd:sequence></xsd:complexType></xsd:element><xsd:simpleType name="uuid"><xsd:restriction base="xsd:string"><xsd:pattern value="[0-9a-zA-Z]{8}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{12}"/></xsd:restriction></xsd:simpleType><xsd:complexType name="xmlDocument"><xsd:sequence><xsd:any/></xsd:sequence></xsd:complexType><xsd:complexType name="row"><xsd:sequence><xsd:element sql:field="[i_zero]" name="C00" type="xsd:long" minOccurs="0"/><xsd:element sql:field="[i_one]" name="C01" type="xsd:long" minOccurs="0"/><xsd:element sql:field="[i_minus]" name="C02" type="xsd:long" minOccurs="0"/><xsd:element sql:field="[i_max]" name="C03" type="xsd:long" minOccurs="0"/><xsd:element sql:field="[i_min]" name="C04" type="xsd:long" minOccurs="0"/><xsd:element sql:field="[i_2p53]" name="C05" type="xsd:long" minOccurs="0 …
```

### 15. client to server, at 0.029 s (to 0.029 s)

- TYPE `text/xml`; 2 records, data of 61 to 341 bytes, 402 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `19 00 00 00` ×1, `` ×1
- text XML, 402 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><EndSession xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="3B340A75-FF3E-4D7D-BD69-CF44A3D980D7"/></soap:Header><soap:Body><Execute xmlns="urn:schemas-microsoft-com:xml-analysis"><Command><Statement xmlns="urn:schemas-microsoft-com:xml-analysis"/></Command><Properties/></Execute></soap:Body></soap:Envelope>
```

### 16. server to client, at 0.029 s (to 0.029 s)

- TYPE `application/sx+xpress`; 1 records, data of 336 to 336 bytes, 336 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `18 00 00 00` ×1
- decompresses: 336 bytes to 712
- binary XML version 1, declaration "version=1.0 encoding=UTF-16 standalone=0"; 5 elements; name definitions 11, qname definitions 7 (the first at byte 146, the last at byte 614 of 712); flushes 0; extensions []; tokens: SQL-NCHAR 3, QNAMEDEF-TOKEN 7, NAMEDEF-TOKEN 11, ENDATTRIBUTES-TOKEN 3, ATTRIBUTE-TOKEN 3, ENDELEMENT-TOKEN 5, ELEMENT-TOKEN 5, ENCODING-TOKEN 1, XMLDECL-TOKEN 1

```
<soap:Envelope xmlns:soap:="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns:="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns:="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```
