# A server with binary XML or compression switched off

The Network section of `C:\Program Files\Microsoft SQL Server\MSAS16.SCOOTMD\OLAP\Config\msmdsrv.ini` as it was:

```xml
<Network><Listener><RequestSizeThreshold>4095</RequestSizeThreshold><MaxAllowedRequestSize>0</MaxAllowedRequestSize><ServerSendTimeout>60000</ServerSendTimeout><ServerReceiveTimeout>60000</ServerReceiveTimeout><IPV4Support>2</IPV4Support><IPV6Support>2</IPV6Support></Listener><TCP><MaxPendingSendCount>12</MaxPendingSendCount><MaxPendingReceiveCount>4</MaxPendingReceiveCount><MinPendingReceiveCount>2</MinPendingReceiveCount><MaxCompletedReceiveCount>9</MaxCompletedReceiveCount><ScatterReceiveMultiplier>5</ScatterReceiveMultiplier><MaxPendingAcceptExCount>10</MaxPendingAcceptExCount><MinPendingAcceptExCount>2</MinPendingAcceptExCount><InitialConnectTimeout>10</InitialConnectTimeout><SendBufferSize>7300</SendBufferSize><SocketOptions><SendBufferSize>0</SendBufferSize><ReceiveBufferSize>0</ReceiveBufferSize><DisableNonblockingMode>1</DisableNonblockingMode><EnableNagleAlgorithm>0</EnableNagleAlgorithm><EnableLingerOnClose>0</EnableLingerOnClose><LingerTimeout>0</LingerTimeout></SocketOptions></TCP><Requests><EnableBinaryXML>0</EnableBinaryXML><EnableCompression>0</EnableCompression></Requests><Responses><EnableBinaryXML>1</EnableBinaryXML><EnableCompression>1</EnableCompression><CompressionLevel>9</CompressionLevel></Responses><ListenOnlyOnLocalConnections>0</ListenOnlyOnLocalConnections><ListenOnTCPConnections>1</ListenOnTCPConnections></Network>
```


## multidimensional: as installed

| scoot asks for | opened | the reply's TYPE | the server's OPTIONS byte | rows | read |
|---|---|---|---|---|---|
| `0x00` | yes | `text/xml` | `0x00` | 1 | no error |
| `0x08` | yes | `application/sx` | `0x08` | 1 | no error |
| `0x10` | yes | `application/xml+xpress` | `0x10` | 1 | no error |
| `0x18` | yes | `application/sx+xpress` | `0x18` | 1 | no error |

## multidimensional: `EnableBinaryXML` 0

| scoot asks for | opened | the reply's TYPE | the server's OPTIONS byte | rows | read |
|---|---|---|---|---|---|
| `0x00` | yes | `text/xml` | `0x00` | 1 | no error |
| `0x08` | yes | `text/xml` | `0x00` | 1 | no error |
| `0x10` | yes | `application/xml+xpress` | `0x10` | 1 | no error |
| `0x18` | yes | `application/xml+xpress` | `0x10` | 1 | no error |

## multidimensional: `EnableCompression` 0

| scoot asks for | opened | the reply's TYPE | the server's OPTIONS byte | rows | read |
|---|---|---|---|---|---|
| `0x00` | yes | `text/xml` | `0x00` | 1 | no error |
| `0x08` | yes | `application/sx` | `0x08` | 1 | no error |
| `0x10` | yes | `text/xml` | `0x00` | 1 | no error |
| `0x18` | yes | `application/sx` | `0x08` | 1 | no error |

## multidimensional: `EnableBinaryXML` 0 and `EnableCompression` 0

| scoot asks for | opened | the reply's TYPE | the server's OPTIONS byte | rows | read |
|---|---|---|---|---|---|
| `0x00` | yes | `text/xml` | `0x00` | 1 | no error |
| `0x08` | yes | `text/xml` | `0x00` | 1 | no error |
| `0x10` | yes | `text/xml` | `0x00` | 1 | no error |
| `0x18` | yes | `text/xml` | `0x00` | 1 | no error |

## multidimensional: put back: both 1

| scoot asks for | opened | the reply's TYPE | the server's OPTIONS byte | rows | read |
|---|---|---|---|---|---|
| `0x00` | yes | `text/xml` | `0x00` | 1 | no error |
| `0x08` | yes | `application/sx` | `0x08` | 1 | no error |
| `0x10` | yes | `application/xml+xpress` | `0x10` | 1 | no error |
| `0x18` | yes | `application/sx+xpress` | `0x18` | 1 | no error |
