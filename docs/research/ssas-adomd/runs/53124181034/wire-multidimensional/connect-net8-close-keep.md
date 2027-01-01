# connect-net8-close-keep

runtime net8; scenario close-keep; database awmd; setting 'Protection Level=Connect'; statement ; more ; exit code 0; server's CPU until a second after the client ended 0 s

What the client said:

```
scenario close-keep as runnervm4wwbs\scootreader on .NET 8.0.34, Microsoft.AnalysisServices.AdomdClient 19.120.4.0 (file 17.0.106.18)
2.128 opened: server 16.0.42.209, session one
2.136 closed, session kept
```

## conn-1: 3696 bytes to the server in 5 messages, 9600 bytes to the client in 5 messages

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
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><AuthenticateResponse xmlns="http://schemas.microsoft.com/analysisservices/2003/ext"><return><SspiHandshake>oYH2MIHzoAMKAQGhDAYKKwYBBAGCNwICCqKB3QSB2k5UTE1TU1AAAgAAABoAGgA4AAAABcKKop8q 
u65vtqdoUAEBAAAAAACIAIgAUgAAAAoAfE8AAAAPcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwAC 
ABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwABABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIA 
cwAEABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3AGIAcwADABoAcgB1AG4AbgBlAHIAdgBtADQAdwB3 
AGIAcwAHAAgAOiNLDN2Z3QEAAAAA 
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
      <SspiHandshake>oV4wXKJaBFhOVExNU1NQAAMAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAAAAAAWAAAAAAAAABYAAAAAAAAAFgAAAAFwoiiCgB8TwAAAA8EzNhx7RtfI2A52kG1bUe2</SspiHandshake>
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

- TYPE `text/xml`; 1 records, data of 557 to 557 bytes, 557 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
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

### 6. server to client, at 0.013 s (to 0.013 s)

- TYPE `application/xml+xpress`; 1 records, data of 7083 to 7083 bytes, 7083 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 7083 bytes to 38206
- text XML, 38206 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700="http://schemas.microsoft.com/analysisservices/2018/engin …
```

### 7. client to server, at 0.013 s (to 0.013 s)

- TYPE `text/xml`; 1 records, data of 1078 to 1078 bytes, 1078 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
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
          <DbpropMsmdActivityID>2a3ff240-9427-490b-9029-f69c40182b1d</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>3282d2f5-7ba9-446e-9953-fd7b807ea7f9</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>2a3ff240-9427-490b-9029-f69c40182b1d</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Execute>
  </Body>
</Envelope>
```

### 8. server to client, at 0.016 s (to 0.016 s)

- TYPE `application/xml+xpress`; 1 records, data of 268 to 268 bytes, 268 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 268 bytes to 401
- text XML, 401 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Header><Session xmlns="urn:schemas-microsoft-com:xml-analysis" SessionId="5C303FB1-7A95-453D-918E-44CD1D7F250A"/></soap:Header><soap:Body><ExecuteResponse xmlns="urn:schemas-microsoft-com:xml-analysis"><return><root xmlns="urn:schemas-microsoft-com:xml-analysis:empty"/></return></ExecuteResponse></soap:Body></soap:Envelope>
```

### 9. client to server, at 0.017 s (to 0.017 s)

- TYPE `text/xml`; 1 records, data of 1151 to 1151 bytes, 1151 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `11 00 00 00` ×1
- text XML, 1151 bytes

```
﻿<Envelope xmlns="http://schemas.xmlsoap.org/soap/envelope/">
  <Header>
    <XA:Session soap:mustUnderstand="1" SessionId="5C303FB1-7A95-453D-918E-44CD1D7F250A" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:XA="urn:schemas-microsoft-com:xml-analysis" />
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
          <DbpropMsmdActivityID>2a3ff240-9427-490b-9029-f69c40182b1d</DbpropMsmdActivityID>
          <DbpropMsmdRequestID>91736e8b-9bf1-48ce-a40e-c1745330089c</DbpropMsmdRequestID>
          <DbpropMsmdCurrentActivityID>2a3ff240-9427-490b-9029-f69c40182b1d</DbpropMsmdCurrentActivityID>
        </PropertyList>
      </Properties>
    </Discover>
  </Body>
</Envelope>
```

### 10. server to client, at 0.017 s (to 0.017 s)

- TYPE `application/xml+xpress`; 1 records, data of 1233 to 1233 bytes, 1233 in all; flags of the first 110, of the last 110; an ID of 0 bytes
- OPTIONS: `10 00 00 00` ×1
- decompresses: 1233 bytes to 4176
- text XML, 4176 bytes

```
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><DiscoverResponse xmlns="urn:schemas-microsoft-com:xml-analysis" xmlns:ddl2="http://schemas.microsoft.com/analysisservices/2003/engine/2" xmlns:ddl2_2="http://schemas.microsoft.com/analysisservices/2003/engine/2/2" xmlns:ddl100="http://schemas.microsoft.com/analysisservices/2008/engine/100" xmlns:ddl100_100="http://schemas.microsoft.com/analysisservices/2008/engine/100/100" xmlns:ddl200="http://schemas.microsoft.com/analysisservices/2010/engine/200" xmlns:ddl200_200="http://schemas.microsoft.com/analysisservices/2010/engine/200/200" xmlns:ddl300="http://schemas.microsoft.com/analysisservices/2011/engine/300" xmlns:ddl300_300="http://schemas.microsoft.com/analysisservices/2011/engine/300/300" xmlns:ddl400="http://schemas.microsoft.com/analysisservices/2012/engine/400" xmlns:ddl400_400="http://schemas.microsoft.com/analysisservices/2012/engine/400/400" xmlns:ddl410="http://schemas.microsoft.com/analysisservices/2012/engine/410" xmlns:ddl410_410="http://schemas.microsoft.com/analysisservices/2012/engine/410/410" xmlns:ddl500="http://schemas.microsoft.com/analysisservices/2013/engine/500" xmlns:ddl500_500="http://schemas.microsoft.com/analysisservices/2013/engine/500/500" xmlns:ddl600="http://schemas.microsoft.com/analysisservices/2013/engine/600" xmlns:ddl600_600="http://schemas.microsoft.com/analysisservices/2013/engine/600/600" xmlns:ddl700="http://schemas.microsoft.com/analysisservices/2018/engin …
```
