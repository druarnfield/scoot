# connect-net8-close-halfway

runtime net8; scenario close-halfway; database benchmd; setting 'Protection Level=Connect'; statement 1-dense.mdx; more ; exit code 0; server's CPU until a second after the client ended 10.78 s

What the client said:

```
scenario close-halfway as runnervm4wwbs\scootreader on .NET 8.0.34, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
2.121 opened: server 16.0.42.209, session one
3.615 1000 rows read, closing the reader
8.541 reader closed
8.553 closed
```

## conn-1: 5880 bytes to the server in 7 messages, 125336192 bytes to the client in 7 messages

### 1. client to server, at 0.000 s (to 0.000 s)

- TYPE `text/xml`; 1 records, data of 416 to 416 bytes, 416 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- text XML, 416 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Body>
    <Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext">
      <SspiHandshake>YIGABgYrBgEFBQKgdjB0oDAwLgYKKwYBBAGCNwICCgYJKoZIgvcSAQICBgkqhkiG9xIBAgIGCisGAQQBgjcCAh6iQAQ+TlRMTVNTUAABAAAAB7IIogkACQA1AAAADQANACgAAAAKAHxPAAAAD1JVTk5FUlZNNFdXQlNXT1JLR1JPVVA=</SspiHandshake>
    </Authenticate>
  </Body>
</Envelope>
```

### 2. server to client, at 0.001 s (to 0.001 s)

- TYPE `text/xml`; 1 records, data of 607 to 607 bytes, 607 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- text XML, 607 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oYH2MIHzoAMKAQGhDAYKKwYBBAGCNwICCqKB3QSB2k5UTE1TU1AAAgAAABoAGgA4AAAABcKKoiiF 
oDdBl7f4XwEBAAAAAACIAIgAUgAAAAoAfE8AAAAPcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwAC 
ABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwABABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIA 
cwAEABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwADABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3 
AGIAcwAHAAgAvwDBOt2Z3QEAAAAA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 3. client to server, at 0.006 s (to 0.006 s)

- TYPE `text/xml`; 1 records, data of 368 to 368 bytes, 368 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 368 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Body>
    <Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext">
      <SspiHandshake>oV4wXKJaBFhOVExNU1NQAAMAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAFwoiiCgB8TwAAAA8s545PRhvO16ulxtNcSYOO</SspiHandshake>
    </Authenticate>
  </Body>
</Envelope>
```

### 4. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/xml+xpress`; 1 records, data of 220 to 220 bytes, 220 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 220 bytes to 279
- text XML, 279 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oQcwBaADCgEA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.021 s (to 0.021 s)

- TYPE `text/xml`; 1 records, data of 560 to 560 bytes, 560 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 560 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <Version Sequence="926" xmlns="http://schemas.microsoft.com/analysisservices/2003/engine/2" />
  </Header>
  <Body>
    <Discover xmlns="urn:schemas-microsoft-com:xml-analysis">
      <RequestType>DISCOVER_PROPERTIES</RequestType>
      <Restrictions />
      <Properties>
        <PropertyList>
          <Catalog>benchmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
        </PropertyList>
      </Properties>
    </Discover>
  </Body>
</Envelope>
```

### 6. server to client, at 0.022 s (to 0.022 s)

- TYPE `application/xml+xpress`; 1 records, data of 7085 to 7085 bytes, 7085 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 7085 bytes to 38209
- text XML, 38209 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700="http://schemas.microsoft.com/analysisservices/2018/engin …
```

### 7. client to server, at 0.023 s (to 0.023 s)

- TYPE `text/xml`; 1 records, data of 1081 to 1081 bytes, 1081 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 1081 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <BeginSession soap:mustUnderstand="1" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns="urn:schemas-microsoft-com:xml-analysis" />
    <Version Sequence="926" xmlns="http://schemas.microsoft.com/analysisservices/2003/engine/2" /><NamespaceCompatibility xmlns="http://schemas.microsoft.com/analysisservices/2003/xmla" mustUnderstand="0"/></Header>
  <Body>
    <Execute xmlns="urn:schemas-microsoft-com:xml-analysis">
      <Command>
        <Statement />
      </Command>
      <Properties>
        <PropertyList>
          <Catalog>benchmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <DbpropMsmdActivityID>ed57151c-4d19-4feb-a5a8-c68702273b32</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>45317fa3-c547-4613-8c81-9bc6f329b425</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>ed57151c-4d19-4feb-a5a8-c68702273b32</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 8. server to client, at 0.025 s (to 0.025 s)

- TYPE `application/xml+xpress`; 1 records, data of 268 to 268 bytes, 268 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 268 bytes to 401
- text XML, 401 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="D6CFBF2D-B154-4021-A787-D2447C64C4F4"/></soap:Header><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

### 9. client to server, at 0.027 s (to 0.027 s)

- TYPE `text/xml`; 1 records, data of 1154 to 1154 bytes, 1154 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 1154 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <XA:Session soap:mustUnderstand="1" SessionId="D6CFBF2D-B154-4021-A787-D2447C64C4F4" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:XA="urn:schemas-microsoft-com:xml-analysis" />
  </Header>
  <Body>
    <Discover xmlns="urn:schemas-microsoft-com:xml-analysis">
      <RequestType>DISCOVER_PROPERTIES</RequestType>
      <Restrictions>
        <RestrictionList>
          <PropertyName>DBMSVersion</PropertyName>
        </RestrictionList>
      </Restrictions>
      <Properties>
        <PropertyList>
          <Catalog>benchmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <Content>SchemaData</Content>
          <Format>Tabular</Format>
          <DbpropMsmdActivityID>ed57151c-4d19-4feb-a5a8-c68702273b32</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>c383a09b-cfa8-42b4-b9e3-db553d505e85</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>ed57151c-4d19-4feb-a5a8-c68702273b32</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Discover>
  </Body>
</Envelope>
```

### 10. server to client, at 0.027 s (to 0.027 s)

- TYPE `application/xml+xpress`; 1 records, data of 1233 to 1233 bytes, 1233 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 1233 bytes to 4176
- text XML, 4176 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700="http://schemas.microsoft.com/analysisservices/2018/engin …
```

### 11. client to server, at 0.047 s (to 0.047 s)

- TYPE `text/xml`; 1 records, data of 1204 to 1204 bytes, 1204 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 1204 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <XA:Session soap:mustUnderstand="1" SessionId="D6CFBF2D-B154-4021-A787-D2447C64C4F4" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:XA="urn:schemas-microsoft-com:xml-analysis" />
  </Header>
  <Body>
    <Execute xmlns="urn:schemas-microsoft-com:xml-analysis">
      <Command>
        <Statement>SELECT {[Measures].[Amount], [Measures].[Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Day].[Day].[Day].MEMBERS ON ROWS
FROM [Bench]
</Statement>
      </Command>
      <Properties>
        <PropertyList>
          <Catalog>benchmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <Format>Tabular</Format>
          <Content>SchemaData</Content>
          <DbpropMsmdActivityID>ed57151c-4d19-4feb-a5a8-c68702273b32</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>50d99f9d-099e-4ebc-b7b2-92bdce96972e</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>ed57151c-4d19-4feb-a5a8-c68702273b32</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 12. server to client, at 1.489 s (to 6.451 s)

- TYPE `application/xml+xpress`; 17168 records, data of 7246 to 7288 bytes, 125120314 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1, `` ×17167
- decompresses: 125120314 bytes to 1465170060
- text XML, 1465170060 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:msxmla="http://schemas.microsoft.com/analysisservices/2003/xmla"><xsd:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:sql="urn:schemas-microsoft-com:xml-sql" elementFormDefault="qualified"><xsd:element name="root"><xsd:complexType><xsd:sequence minOccurs="0" maxOccurs="unbounded"><xsd:element name="row" type="row"/></xsd:sequence></xsd:complexType></xsd:element><xsd:simpleType name="uuid"><xsd:restriction base="xsd:string"><xsd:pattern value="[0-9a-zA-Z]{8}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{12}"/></xsd:restriction></xsd:simpleType><xsd:complexType name="xmlDocument"><xsd:sequence><xsd:any/></xsd:sequence></xsd:complexType><xsd:complexType name="row"><xsd:sequence><xsd:element sql:field="[Customer].[Customer].[Customer].[MEMBER_CAPTION]" name="_x005B_Customer_x005D_._x005B_Customer_x005D_._x005B_Customer_x005D_._x005B_MEMBER_CAPTION_x005D_" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[Day].[Day].[Day].[MEMBER_CAPTION]" name="_x005B_Day_x005D_._x005B_Day_x005D_._x005B_Day_x005D_._x005B_MEMBER_CAPTION_x005D_" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[Measures].[Amount]" name="_x005B_Meas …
```

### 13. client to server, at 6.463 s (to 6.463 s)

- TYPE `text/xml`; 1 records, data of 924 to 924 bytes, 924 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 924 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <EndSession soap:mustUnderstand="1" SessionId="D6CFBF2D-B154-4021-A787-D2447C64C4F4" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns="urn:schemas-microsoft-com:xml-analysis" />
  </Header>
  <Body>
    <Execute xmlns="urn:schemas-microsoft-com:xml-analysis">
      <Command>
        <Statement />
      </Command>
      <Properties>
        <PropertyList>
          <Catalog>benchmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <DbpropMsmdActivityID>ed57151c-4d19-4feb-a5a8-c68702273b32</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>968033ec-5ff6-44c7-b9de-9a077d586ed9</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>ed57151c-4d19-4feb-a5a8-c68702273b32</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 14. server to client, at 6.463 s (to 6.463 s)

- TYPE `application/xml+xpress`; 1 records, data of 186 to 186 bytes, 186 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 186 bytes to 268
- text XML, 268 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```
