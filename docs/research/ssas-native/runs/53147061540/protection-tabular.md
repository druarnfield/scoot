# Protection, the native provider, tabular

MSOLAP is C:\Program Files\Microsoft Analysis Services\AS OLEDB\140\msolap.dll, version 2022.0160.0042.209 ((releases/SQL22).220906-0628)

With the server as installed (`RequiredProtectionLevel` 1), the provider asked for each level in its connection string:

- `` (nothing, when empty): exit code 0. 
- `ProtectionLevel=PktIntegrity` (nothing, when empty): exit code 1. 0.045 failed: System.Data.OleDb.OleDbException: The 'ProtectionLevel' property was not recognized.
- `Protection Level=Pkt Integrity` (nothing, when empty): exit code 1. 0.027 failed: System.Data.OleDb.OleDbException: An error was encountered in the transport layer.
- `ProtectionLevel=Connect` (nothing, when empty): exit code 1. 0.028 failed: System.Data.OleDb.OleDbException: The 'ProtectionLevel' property was not recognized.
- `Protection Level=Connect` (nothing, when empty): exit code 1. 0.025 failed: System.Data.OleDb.OleDbException: An error was encountered in the transport layer.

`Security\DataProtection\RequiredProtectionLevel` in `C:\Program Files\Microsoft SQL Server\MSAS16.MSSQLSERVER\OLAP\Config\msmdsrv.ini` is set to `0` and the service restarted (it listens on 2383); nothing else is changed. Then:

- `` (nothing, when empty): exit code 0. 
- `ProtectionLevel=PktIntegrity` (nothing, when empty): exit code 1. 0.028 failed: System.Data.OleDb.OleDbException: The 'ProtectionLevel' property was not recognized.
- `Protection Level=Pkt Integrity` (nothing, when empty): exit code 0. 
- `ProtectionLevel=Connect` (nothing, when empty): exit code 1. 0.028 failed: System.Data.OleDb.OleDbException: The 'ProtectionLevel' property was not recognized.
- `Protection Level=Connect` (nothing, when empty): exit code 0. 

Taken by the server below the default: integrity-spaced, connect-spaced.
