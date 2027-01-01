# connect-net8-setting5-mdx-types

runtime net8; scenario reader; database awmd; setting 'Protection Level=Connect;Protocol Format=Binary;Transport Compression=None'; statement mdx-types.statement; more ; exit code 0; server's CPU until a second after the client ended 0 s

What the client said:

```
scenario reader as runnervm4wwbs\scootreader on .NET 8.0.34, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
2.117 opened: server 16.0.42.209, session one
2.130 ExecuteReader returned, 12 columns
2.139 1 rows read
2.146 closed
```

## conn-1: 6504 bytes to the server in 7 messages, 47936 bytes to the client in 7 messages

### 1. client to server, at 0.000 s (to 0.000 s)

- TYPE `text/xml`; 1 records, data of 416 to 416 bytes, 416 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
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
- OPTIONS: `00 00 00 00` ×1
- text XML, 607 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oYH2MIHzoAMKAQGhDAYKKwYBBAGCNwICCqKB3QSB2k5UTE1TU1AAAgAAABoAGgA4AAAABcKKov03 
SFFDXzLcdwEBAAAAAACIAIgAUgAAAAoAfE8AAAAPcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwAC 
ABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwABABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIA 
cwAEABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwADABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3 
AGIAcwAHAAgAPGAJj92Z3QEAAAAA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 3. client to server, at 0.006 s (to 0.006 s)

- TYPE `text/xml`; 1 records, data of 368 to 368 bytes, 368 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `01 00 00 00` ×1
- text XML, 368 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Body>
    <Authenticate xmlns="http://schemas.microsoft.com/analysisservices/2003/ext">
      <SspiHandshake>oV4wXKJaBFhOVExNU1NQAAMAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAFwoiiCgB8TwAAAA8xh3yeGysUTXm0zF1QGJmk</SspiHandshake>
    </Authenticate>
  </Body>
</Envelope>
```

### 4. server to client, at 0.007 s (to 0.007 s)

- TYPE `text/xml`; 1 records, data of 279 to 279 bytes, 279 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
- text XML, 279 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oQcwBaADCgEA 
</SspiHandshake></return></AuthenticateResponse></soap:Body></soap:Envelope>
```

### 5. client to server, at 0.008 s (to 0.008 s)

- TYPE `text/xml`; 1 records, data of 557 to 557 bytes, 557 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `01 00 00 00` ×1
- text XML, 557 bytes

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
          <Catalog>awmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
        </PropertyList>
      </Properties>
    </Discover>
  </Body>
</Envelope>
```

### 6. server to client, at 0.011 s (to 0.011 s)

- TYPE `text/xml`; 6 records, data of 1778 to 7288 bytes, 38206 in all; flags of the first 101, of the last 010; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1, `` ×5
- text XML, 38206 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700="http://schemas.microsoft.com/analysisservices/2018/engin …
```

### 7. client to server, at 0.012 s (to 0.012 s)

- TYPE `text/xml`; 1 records, data of 1078 to 1078 bytes, 1078 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `01 00 00 00` ×1
- text XML, 1078 bytes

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
          <Catalog>awmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <DbpropMsmdActivityID>02e7be77-81e5-49da-ad48-6aeb51e45e35</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>88e65e60-a008-44bf-8c4a-3cf265271e8c</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>02e7be77-81e5-49da-ad48-6aeb51e45e35</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 8. server to client, at 0.015 s (to 0.015 s)

- TYPE `text/xml`; 1 records, data of 401 to 401 bytes, 401 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
- text XML, 401 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="65753DB1-4619-43AD-B407-3780D79284E4"/></soap:Header><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

### 9. client to server, at 0.015 s (to 0.015 s)

- TYPE `text/xml`; 1 records, data of 1151 to 1151 bytes, 1151 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `01 00 00 00` ×1
- text XML, 1151 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <XA:Session soap:mustUnderstand="1" SessionId="65753DB1-4619-43AD-B407-3780D79284E4" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:XA="urn:schemas-microsoft-com:xml-analysis" />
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
          <Catalog>awmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <Content>SchemaData</Content>
          <Format>Tabular</Format>
          <DbpropMsmdActivityID>02e7be77-81e5-49da-ad48-6aeb51e45e35</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>71ef805c-1626-48f3-b8ae-1c3be38e2a57</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>02e7be77-81e5-49da-ad48-6aeb51e45e35</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Discover>
  </Body>
</Envelope>
```

### 10. server to client, at 0.016 s (to 0.016 s)

- TYPE `text/xml`; 1 records, data of 4176 to 4176 bytes, 4176 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
- text XML, 4176 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700="http://schemas.microsoft.com/analysisservices/2018/engin …
```

### 11. client to server, at 0.029 s (to 0.029 s)

- TYPE `text/xml`; 1 records, data of 1836 to 1836 bytes, 1836 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `01 00 00 00` ×1
- text XML, 1836 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <XA:Session soap:mustUnderstand="1" SessionId="65753DB1-4619-43AD-B407-3780D79284E4" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:XA="urn:schemas-microsoft-com:xml-analysis" />
  </Header>
  <Body>
    <Execute xmlns="urn:schemas-microsoft-com:xml-analysis">
      <Command>
        <Statement>WITH MEMBER [Measures].[p_int] AS 42
  MEMBER [Measures].[p_big] AS 9007199254740993
  MEMBER [Measures].[p_dbl] AS 0.1
  MEMBER [Measures].[p_third] AS 1 / 3
  MEMBER [Measures].[p_huge] AS 1.5e300
  MEMBER [Measures].[p_16m] AS 16777217.5
  MEMBER [Measures].[p_str] AS "héllo &lt;&amp;&gt; 日本 😀"
  MEMBER [Measures].[p_empty] AS ""
  MEMBER [Measures].[p_date] AS CDate("2024-02-29 13:14:15")
  MEMBER [Measures].[p_bool] AS (1 = 1)
  MEMBER [Measures].[p_false] AS (1 = 2)
  MEMBER [Measures].[p_null] AS NULL
SELECT {[Measures].[p_int], [Measures].[p_big], [Measures].[p_dbl], [Measures].[p_third], [Measures].[p_huge], [Measures].[p_16m], [Measures].[p_str], [Measures].[p_empty], [Measures].[p_date], [Measures].[p_bool], [Measures].[p_false], [Measures].[p_null]} ON COLUMNS FROM [Adventure Works]</Statement>
      </Command>
      <Properties>
        <PropertyList>
          <Catalog>awmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <Format>Tabular</Format>
          <Content>SchemaData</Content>
          <DbpropMsmdActivityID>02e7be77-81e5-49da-ad48-6aeb51e45e35</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>1f4ccb2b-66e4-4cc6-a209-dced1e99d3da</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>02e7be77-81e5-49da-ad48-6aeb51e45e35</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 12. server to client, at 0.031 s (to 0.031 s)

- TYPE `text/xml`; 1 records, data of 3761 to 3761 bytes, 3761 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
- text XML, 3761 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:msxmla="http://schemas.microsoft.com/analysisservices/2003/xmla"><xsd:schema targetNamespace="urn:schemas-microsoft-com:xml-analysis:rowset" xmlns:sql="urn:schemas-microsoft-com:xml-sql" elementFormDefault="qualified"><xsd:element name="root"><xsd:complexType><xsd:sequence minOccurs="0" maxOccurs="unbounded"><xsd:element name="row" type="row"/></xsd:sequence></xsd:complexType></xsd:element><xsd:simpleType name="uuid"><xsd:restriction base="xsd:string"><xsd:pattern value="[0-9a-zA-Z]{8}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{4}-[0-9a-zA-Z]{12}"/></xsd:restriction></xsd:simpleType><xsd:complexType name="xmlDocument"><xsd:sequence><xsd:any/></xsd:sequence></xsd:complexType><xsd:complexType name="row"><xsd:sequence><xsd:element sql:field="[Measures].[p_int]" name="_x005B_Measures_x005D_._x005B_p_int_x005D_" minOccurs="0"/><xsd:element sql:field="[Measures].[p_big]" name="_x005B_Measures_x005D_._x005B_p_big_x005D_" minOccurs="0"/><xsd:element sql:field="[Measures].[p_dbl]" name="_x005B_Measures_x005D_._x005B_p_dbl_x005D_" minOccurs="0"/><xsd:element sql:field="[Measures].[p_third]" name="_x005B_Measures_x005D_._x005B_p_third_x005D_" minOccurs="0"/><xsd:element sql:f …
```

### 13. client to server, at 0.043 s (to 0.043 s)

- TYPE `text/xml`; 1 records, data of 921 to 921 bytes, 921 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `01 00 00 00` ×1
- text XML, 921 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <EndSession soap:mustUnderstand="1" SessionId="65753DB1-4619-43AD-B407-3780D79284E4" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns="urn:schemas-microsoft-com:xml-analysis" />
  </Header>
  <Body>
    <Execute xmlns="urn:schemas-microsoft-com:xml-analysis">
      <Command>
        <Statement />
      </Command>
      <Properties>
        <PropertyList>
          <Catalog>awmd</Catalog>
          <LocaleIdentifier>127</LocaleIdentifier>
          <DbpropMsmdActivityID>02e7be77-81e5-49da-ad48-6aeb51e45e35</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>a5f6c112-6d17-4ffa-b5cb-150354aea3e7</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>02e7be77-81e5-49da-ad48-6aeb51e45e35</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 14. server to client, at 0.048 s (to 0.048 s)

- TYPE `text/xml`; 1 records, data of 268 to 268 bytes, 268 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `00 00 00 00` ×1
- text XML, 268 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```
