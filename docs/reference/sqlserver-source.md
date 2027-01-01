# A SQL Server source

For the person who writes a project's files: every key of a source file of type `sqlserver`.

| Key | Described |
|---|---|
| `type` | [A source file](project-layout.md#a-source-file) |
| `host`, `port`, `database`, `authentication`, `user`, `password` | [The connection](#the-connection) |
| `encrypt`, `trust_server_certificate`, `host_name_in_certificate`, `certificate`, `server_certificate`, `tls_min` | [Encrypting a SQL Server connection](sqlserver-encryption.md) |

## The connection

SQL Server takes `host`, `port` (default 1433), `database`, `user`, `password` and [its own encryption keys](sqlserver-encryption.md).

`authentication` is `password`, the default, or `windows`, under which scoot logs in as the Windows account it is running as and the file gives no `user` and no `password`. Its values and rules are the environment's: [How scoot logs in](project-file.md#how-scoot-logs-in).

A `user` with a backslash, `DOMAIN\name`, is a Windows account and `password` is its password, on Linux and on Windows. From Linux the login is NTLM, which a domain with NTLM switched off refuses.

```yaml
# sources/erp.yaml
type: sqlserver
host: erp01.example.internal
database: erp
authentication: windows
```
