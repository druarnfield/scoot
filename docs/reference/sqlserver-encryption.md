# Encrypting a SQL Server connection

For the person who writes a project's files: the six keys that encrypt a connection to SQL Server, the same on an environment and on a SQL Server source.

| Key | Values | Rule |
|---|---|---|
| `encrypt` | `mandatory` (default), `optional`, `disable`, `strict` | `mandatory`: the whole session is encrypted, or the connection fails. `optional`: only the login is, unless the server forces more; the certificate is still checked. `disable`: no TLS, so the login crosses the network unencrypted. `strict`: TDS 8, for SQL Server 2022 or later; the certificate is always checked. SQL Server 2022 as first released (16.0.1000.6) connects under it and then fails every run: it needs a security update or a cumulative update. Tested in part: [what is tested](what-is-tested.md#encrypt-strict). |
| `trust_server_certificate` | `true`, `false` (default) | `true` accepts any certificate |
| `host_name_in_certificate` | a name | The name the certificate must have, when it is not `host` |
| `certificate` | a path | A CA file, `.pem` or `.der`, that the certificate is checked against. For this connection it replaces the system's CAs and `SSL_CERT_FILE` |
| `server_certificate` | a path | The one certificate the server must present, `.pem` or `.der`, compared byte for byte. Its CA, expiry and names are not checked, so it also serves a certificate with no names |
| `tls_min` | `1.0`, `1.1`, `1.2`, `1.3` | The lowest TLS version. Unset is 1.2 |

Six optional keys, on an environment and on a SQL Server source alike. With none of them the whole session is encrypted and the server's certificate is checked: a CA the system trusts must have signed it, and it must name `host`.

```yaml
# part of an environment
# checked against a private CA, reached by an address
host: 192.0.2.17
certificate: /certs/corp-ca.pem
host_name_in_certificate: sql01.example.internal
```

- `validate` refuses a key that can have no effect:
  - `certificate` or `host_name_in_certificate` with `server_certificate`;
  - `trust_server_certificate: true` with `host_name_in_certificate`, `certificate`, `server_certificate` or `encrypt: strict`;
  - any of the other five keys, whatever its value, with `encrypt: disable`.
- `validate` refuses a `certificate` or `server_certificate` whose name does not end in `.pem` or `.der`: no other ending can be read.
- When a refusal turns on what an `{env: NAME}` holds, it comes when the value is read.
- The ending of such a path, and whether a file is there at all, are found when scoot connects.
- `scoot doctor` connects without a run.

## What scoot gives the driver

To the environment and to a SQL Server source scoot always gives the driver `encrypt` and `trustservercertificate` written out, as your settings or scoot's defaults (`mandatory`, `false`) have them, since the driver's own defaults encrypt only the login and check no certificate. It never sets the driver's `connection timeout`.

## Related

[Connect to a SQL Server whose certificate is refused](../how-to/connect-to-a-sql-server-whose-certificate-is-refused.md) says what each refusal at connect means. [What is tested](what-is-tested.md#a-connection-to-sql-server-over-tls) says what was tested.
