# connect-net8-cancel-early

runtime net8; scenario cancel; database bench; setting 'Protection Level=Connect'; statement 1-grid.mdx; more -after 300; exit code 0; server's CPU until a second after the client ended 2.27 s

What the client said:

```
scenario cancel as runnervm4wwbs\scootreader on .NET 8.0.34, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
2.135 opened: server 16.0.42.209, session one
2.223 ExecuteReader called
2.535 Cancel called
3.635 ExecuteReader returned
4.563 Cancel returned
5.254 after 91999 rows: Microsoft.AnalysisServices.AdomdClient.AdomdErrorResponseException: The operation was cancelled by the user.
5.260 connection is Open
5.293 closed
```

## conn-1: 5892 bytes to the server in 7 messages, 4968184 bytes to the client in 7 messages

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
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oYH2MIHzoAMKAQGhDAYKKwYBBAGCNwICCqKB3QSB2k5UTE1TU1AAAgAAABoAGgA4AAAABcKKoqrw 
9AgmuUtoSQEBAAAAAACIAIgAUgAAAAoAfE8AAAAPcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwAC 
ABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwABABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIA 
cwAEABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwADABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3 
AGIAcwAHAAgAE8r6M+OZ3QEAAAAA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 3. client to server, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 1 records, data of 368 to 368 bytes, 368 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 368 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Body>
    <Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext">
      <SspiHandshake>oV4wXKJaBFhOVExNU1NQAAMAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAFwoiiCgB8TwAAAA9h/xdl/IZulsiwJkkjo5cE</SspiHandshake>
    </Authenticate>
  </Body>
</Envelope>
```

### 4. server to client, at 0.008 s (to 0.008 s)

- TYPE `application/xml+xpress`; 1 records, data of 220 to 220 bytes, 220 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 220 bytes to 279
- text XML, 279 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oQcwBaADCgEA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.008 s (to 0.008 s)

- TYPE `text/xml`; 1 records, data of 558 to 558 bytes, 558 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 558 bytes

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
          <Catalog>bench</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
        </PropertyList>
      </Properties>
    </Discover>
  </Body>
</Envelope>
```

### 6. server to client, at 0.013 s (to 0.013 s)

- TYPE `application/xml+xpress`; 1 records, data of 7187 to 7187 bytes, 7187 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 7187 bytes to 38362
- text XML, 38362 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700="http://schemas.microsoft.com/analysisservices/2018/engin …
```

### 7. client to server, at 0.014 s (to 0.014 s)

- TYPE `text/xml`; 1 records, data of 1079 to 1079 bytes, 1079 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 1079 bytes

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
          <Catalog>bench</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <DbpropMsmdActivityID>35c24d9f-e599-4742-9462-788714dac182</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>57e62151-4f88-4289-a227-b27f16d8cad2</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>35c24d9f-e599-4742-9462-788714dac182</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 8. server to client, at 0.017 s (to 0.017 s)

- TYPE `application/xml+xpress`; 1 records, data of 268 to 268 bytes, 268 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 268 bytes to 401
- text XML, 401 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="611904FA-7747-446A-B385-4F390D0CF667"/></soap:Header><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

### 9. client to server, at 0.018 s (to 0.018 s)

- TYPE `text/xml`; 1 records, data of 1152 to 1152 bytes, 1152 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 1152 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <XA:Session soap:mustUnderstand="1" SessionId="611904FA-7747-446A-B385-4F390D0CF667" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:XA="urn:schemas-microsoft-com:xml-analysis" />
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
          <Catalog>bench</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <Content>SchemaData</Content>
          <Format>Tabular</Format>
          <DbpropMsmdActivityID>35c24d9f-e599-4742-9462-788714dac182</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>39c336db-c3a9-4b74-8208-0b8b133eeccb</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>35c24d9f-e599-4742-9462-788714dac182</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Discover>
  </Body>
</Envelope>
```

### 10. server to client, at 0.019 s (to 0.019 s)

- TYPE `application/xml+xpress`; 1 records, data of 1233 to 1233 bytes, 1233 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 1233 bytes to 4176
- text XML, 4176 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700="http://schemas.microsoft.com/analysisservices/2018/engin …
```

### 11. client to server, at 0.120 s (to 0.120 s)

- TYPE `text/xml`; 1 records, data of 1223 to 1223 bytes, 1223 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 1223 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <XA:Session soap:mustUnderstand="1" SessionId="611904FA-7747-446A-B385-4F390D0CF667" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:XA="urn:schemas-microsoft-com:xml-analysis" />
  </Header>
  <Body>
    <Execute xmlns="urn:schemas-microsoft-com:xml-analysis">
      <Command>
        <Statement>SELECT {[Measures].[Total Amount], [Measures].[Total Quantity], [Measures].[Orders]} ON COLUMNS,
  NON EMPTY [bench_fact].[customer].[customer].MEMBERS * [bench_fact].[day].[day].MEMBERS ON ROWS
FROM [Model]
</Statement>
      </Command>
      <Properties>
        <PropertyList>
          <Catalog>bench</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <Format>Tabular</Format>
          <Content>SchemaData</Content>
          <DbpropMsmdActivityID>35c24d9f-e599-4742-9462-788714dac182</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>3fc16c4d-bc55-432e-88a2-5f8b6b4a02fd</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>35c24d9f-e599-4742-9462-788714dac182</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 12. server to client, at 1.522 s (to 2.473 s)

- TYPE `application/xml+xpress`; 680 records, data of 1537 to 7288 bytes, 4950061 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1, `` ×679
- decompresses: 4950061 bytes to 73634549
- text XML, 73634549 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:msxmla="http://schemas.microsoft.com/analysisservices/2003/xmla"><xsd:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:sql="urn:schemas-microsoft-com:xml-sql" elementFormDefault="qualified"><xsd:element name="root"><xsd:complexType><xsd:sequence minOccurs="0" maxOccurs="unbounded"><xsd:element name="row" type="row"/></xsd:sequence></xsd:complexType></xsd:element><xsd:simpleType name="uuid"><xsd:restriction base="xsd:string"><xsd:pattern value="[0-9a-zA-Z]{8}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{12}"/></xsd:restriction></xsd:simpleType><xsd:complexType name="xmlDocument"><xsd:sequence><xsd:any/></xsd:sequence></xsd:complexType><xsd:complexType name="row"><xsd:sequence><xsd:element sql:field="[bench_fact].[customer].[customer].[MEMBER_CAPTION]" name="_x005B_bench_fact_x005D_._x005B_customer_x005D_._x005B_customer_x005D_._x005B_MEMBER_CAPTION_x005D_" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[bench_fact].[day].[day].[MEMBER_CAPTION]" name="_x005B_bench_fact_x005D_._x005B_day_x005D_._x005B_day_x005D_._x005B_MEMBER_CAPTION_x005D_" type="xsd:string" minOccurs="0"/><xsd:element sql:field="[Measures].[Total Am …
```

### 13. client to server, at 3.183 s (to 3.183 s)

- TYPE `text/xml`; 1 records, data of 922 to 922 bytes, 922 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 922 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <EndSession soap:mustUnderstand="1" SessionId="611904FA-7747-446A-B385-4F390D0CF667" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns="urn:schemas-microsoft-com:xml-analysis" />
  </Header>
  <Body>
    <Execute xmlns="urn:schemas-microsoft-com:xml-analysis">
      <Command>
        <Statement />
      </Command>
      <Properties>
        <PropertyList>
          <Catalog>bench</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <DbpropMsmdActivityID>35c24d9f-e599-4742-9462-788714dac182</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>f66f7afa-7fff-423f-9606-26ae2c2f57eb</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>35c24d9f-e599-4742-9462-788714dac182</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 14. server to client, at 3.184 s (to 3.184 s)

- TYPE `application/xml+xpress`; 1 records, data of 186 to 186 bytes, 186 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 186 bytes to 268
- text XML, 268 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

## conn-2: 2428 bytes to the server in 4 messages, 8348 bytes to the client in 4 messages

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
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oYH2MIHzoAMKAQGhDAYKKwYBBAGCNwICCqKB3QSB2k5UTE1TU1AAAgAAABoAGgA4AAAABcKKonXX 
IxiEey07SgEBAAAAAACIAIgAUgAAAAoAfE8AAAAPcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwAC 
ABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwABABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIA 
cwAEABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwADABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3 
AGIAcwAHAAgAmuNvNeOZ3QEAAAAA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 3. client to server, at 0.003 s (to 0.003 s)

- TYPE `text/xml`; 1 records, data of 368 to 368 bytes, 368 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 368 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Body>
    <Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext">
      <SspiHandshake>oV4wXKJaBFhOVExNU1NQAAMAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAFwoiiCgB8TwAAAA/WygYUDHra3t08iJsVTcaR</SspiHandshake>
    </Authenticate>
  </Body>
</Envelope>
```

### 4. server to client, at 0.003 s (to 0.003 s)

- TYPE `application/xml+xpress`; 1 records, data of 220 to 220 bytes, 220 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 220 bytes to 279
- text XML, 279 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oQcwBaADCgEA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.004 s (to 0.004 s)

- TYPE `text/xml`; 1 records, data of 558 to 558 bytes, 558 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 558 bytes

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
          <Catalog>bench</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
        </PropertyList>
      </Properties>
    </Discover>
  </Body>
</Envelope>
```

### 6. server to client, at 0.005 s (to 0.005 s)

- TYPE `application/xml+xpress`; 1 records, data of 7187 to 7187 bytes, 7187 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 7187 bytes to 38362
- text XML, 38362 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700="http://schemas.microsoft.com/analysisservices/2018/engin …
```

### 7. client to server, at 0.005 s (to 0.005 s)

- TYPE `text/xml`; 1 records, data of 988 to 988 bytes, 988 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 988 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <XA:Session soap:mustUnderstand="1" SessionId="611904FA-7747-446A-B385-4F390D0CF667" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:XA="urn:schemas-microsoft-com:xml-analysis" />
  </Header>
  <Body>
    <Execute xmlns="urn:schemas-microsoft-com:xml-analysis">
      <Command>
        <Cancel xmlns="http://schemas.microsoft.com/analysisservices/2003/engine" />
      </Command>
      <Properties>
        <PropertyList>
          <Catalog>bench</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <DbpropMsmdActivityID>1dc57960-ecef-47ff-9f48-c827c3a25c3a</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>c6dca0b5-28a1-4c62-9c97-0936121cc1b2</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>1dc57960-ecef-47ff-9f48-c827c3a25c3a</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 8. server to client, at 0.007 s (to 0.007 s)

- TYPE `application/xml+xpress`; 1 records, data of 186 to 186 bytes, 186 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 186 bytes to 268
- text XML, 268 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```
