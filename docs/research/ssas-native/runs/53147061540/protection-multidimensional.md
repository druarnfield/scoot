# Protection, the native provider, multidimensional

MSOLAP is C:\Program Files\Microsoft Analysis Services\AS OLEDB\140\msolap.dll, version 2022.0160.0042.209 ((releases/SQL22).220906-0628)

With the server as installed (`RequiredProtectionLevel` 1), the provider asked for each level in its connection string:

- `` (nothing, when empty): exit code 0. 
- `ProtectionLevel=PktIntegrity` (nothing, when empty): exit code 1. 0.071 failed: System.Data.OleDb.OleDbException: XML for Analysis parser: The 'ProtectionLevel' property was not recognized.
- `Protection Level=Pkt Integrity` (nothing, when empty): exit code 1. 0.043 failed: System.Data.OleDb.OleDbException: An error was encountered in the transport layer.
- `ProtectionLevel=Connect` (nothing, when empty): exit code 1. 0.047 failed: System.Data.OleDb.OleDbException: XML for Analysis parser: The 'ProtectionLevel' property was not recognized.
- `Protection Level=Connect` (nothing, when empty): exit code 1. 0.046 failed: System.Data.OleDb.OleDbException: An error was encountered in the transport layer.

`Security\DataProtection\RequiredProtectionLevel` in `C:\Program Files\Microsoft SQL Server\MSAS16.SCOOTMD\OLAP\Config\msmdsrv.ini` is set to `0` and the service restarted (it listens on 62186); nothing else is changed. Then:

- `` (nothing, when empty): exit code 0. 
- `ProtectionLevel=PktIntegrity` (nothing, when empty): exit code 1. 0.041 failed: System.Data.OleDb.OleDbException: XML for Analysis parser: The 'ProtectionLevel' property was not recognized.
- `Protection Level=Pkt Integrity` (nothing, when empty): exit code 0. 
- `ProtectionLevel=Connect` (nothing, when empty): exit code 1. 0.042 failed: System.Data.OleDb.OleDbException: XML for Analysis parser: The 'ProtectionLevel' property was not recognized.
- `Protection Level=Connect` (nothing, when empty): exit code 0. 

Taken by the server below the default: integrity-spaced, connect-spaced.
