# Protection, tabular

The server's settings file is `C:\Program Files\Microsoft SQL Server\MSAS16.MSSQLSERVER\OLAP\Config\msmdsrv.ini`. Its Security section as installed:

```xml
<Security><DataProtection><RequiredProtectionLevel>1</RequiredProtectionLevel></DataProtection><AdministrativeDataProtection><RequiredProtectionLevel>1</RequiredProtectionLevel></AdministrativeDataProtection><RequireClientAuthentication>1</RequireClientAuthentication><SecurityPackageList /><DisableClientImpersonation>0</DisableClientImpersonation><BuiltinAdminsAreServerAdmins>1</BuiltinAdminsAreServerAdmins><ServiceAccountIsServerAdmin>1</ServiceAccountIsServerAdmin><ErrorMessageMode>2</ErrorMessageMode><CellPermissionMode>0</CellPermissionMode><HighTrustTokenSignerCert /><NormalTrustTokenSignerCert /><ServerSchannelTokenSignerCert /></Security>
```

With the server as installed, the driver asked for each protection level in its connection string:

- `` (as the driver comes, when empty): exit code 0, the statement cannot be read in what the client sent. 
- `Protection Level=Pkt Integrity` (as the driver comes, when empty): exit code 1, the statement cannot be read in what the client sent. 2.126 failed: Microsoft.AnalysisServices.AdomdClient.AdomdConnectionException: A connection cannot be made. Ensure that the server is running. <- System.IO.IOException: DIME protocol error: The required bytes cannot be read from the stream.
- `Protection Level=Connect` (as the driver comes, when empty): exit code 1, the statement cannot be read in what the client sent. 2.111 failed: Microsoft.AnalysisServices.AdomdClient.AdomdConnectionException: A connection cannot be made. Ensure that the server is running. <- System.IO.IOException: DIME protocol error: The required bytes cannot be read from the stream.
- `Protection Level=None` (as the driver comes, when empty): exit code 1, the statement cannot be read in what the client sent. 2.094 failed: Microsoft.AnalysisServices.AdomdClient.AdomdConnectionException: The connection either timed out or was lost. <- System.IO.IOException: DIME protocol error: The required bytes cannot be read from the stream.

Nothing readable: the server's required protection level is lowered.
`Security\DataProtection\RequiredProtectionLevel` was `1` (empty: not in the file) and is set to `0`; nothing else is changed.
The service MSSQLServerOLAPService was restarted; it listens on 2383. Its Security section now:

```xml
<Security><DataProtection><RequiredProtectionLevel>0</RequiredProtectionLevel></DataProtection><AdministrativeDataProtection><RequiredProtectionLevel>1</RequiredProtectionLevel></AdministrativeDataProtection><RequireClientAuthentication>1</RequireClientAuthentication><SecurityPackageList /><DisableClientImpersonation>0</DisableClientImpersonation><BuiltinAdminsAreServerAdmins>1</BuiltinAdminsAreServerAdmins><ServiceAccountIsServerAdmin>1</ServiceAccountIsServerAdmin><ErrorMessageMode>2</ErrorMessageMode><CellPermissionMode>0</CellPermissionMode><HighTrustTokenSignerCert /><NormalTrustTokenSignerCert /><ServerSchannelTokenSignerCert /></Security>
```

- `` (as the driver comes, when empty): exit code 0, the statement cannot be read in what the client sent. 
- `Protection Level=Pkt Integrity` (as the driver comes, when empty): exit code 0, the statement can be read in what the client sent. 
- `Protection Level=Connect` (as the driver comes, when empty): exit code 0, the statement can be read in what the client sent. 
- `Protection Level=None` (as the driver comes, when empty): exit code 1, the statement cannot be read in what the client sent. 2.099 failed: Microsoft.AnalysisServices.AdomdClient.AdomdConnectionException: The connection either timed out or was lost. <- System.IO.IOException: DIME protocol error: The required bytes cannot be read from the stream.

Readable and taken by the server: integrity, connect.
