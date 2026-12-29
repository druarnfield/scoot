# A SQL Server source

For the person who writes a project's files: every key of a source file of type `sqlserver`.

| Key | Described |
|---|---|
| `type` | [A source file](project-layout.md#a-source-file) |
| `host`, `port`, `database`, `user`, `password` | [The connection](#the-connection) |
| `encrypt`, `trust_server_certificate`, `host_name_in_certificate`, `certificate`, `server_certificate`, `tls_min` | [Encrypting a SQL Server connection](sqlserver-encryption.md) |

## The connection

SQL Server takes `host`, `port` (default 1433), `database`, `user`, `password` and [its own encryption keys](sqlserver-encryption.md).
