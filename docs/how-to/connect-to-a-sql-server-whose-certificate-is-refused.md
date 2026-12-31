# Connect to a SQL Server whose certificate is refused

For the operator whose connection to SQL Server fails over its certificate: how to read the refusal, and how to give scoot the CA, the name or the certificate that gets the connection made.

You'll need:

- A project whose environment or SQL Server source names the server, and the variables it reads.
- From the server's administrator, whichever of these the refusal asks for: the CA that signed the server's certificate, the name on the certificate, or the certificate itself.

The commands here are written as the binary takes them, `scoot run`. [Install scoot](install-scoot.md) has how to get scoot, what a project needs before its first command, and how to give the image these commands.

SQL Server connections are encrypted by default, and the server's certificate is checked. The six keys that change this are in [Encrypting a SQL Server connection](../reference/sqlserver-encryption.md), the same on the environment and on a SQL Server source. For Oracle, see [Connect to Oracle over TCPS](connect-to-oracle-over-tcps.md).

## The project

The examples use this project, which reads `Sales.SalesTerritory` from Microsoft's Adventure Works database. It sets none of the six keys yet.

```yaml
# scoot_project.yaml
name: adventure_works
engine: 0.3.1
default_environment: prod
environments:
  prod:
    host: {env: WAREHOUSE_HOST}
    database: landing_zone
    user: {env: WAREHOUSE_USER}
    password: {env: WAREHOUSE_PASSWORD}
```

```yaml
# sources/aw_sqlserver.yaml
type: sqlserver
host: {env: AW_SQLSERVER_HOST}
database: AdventureWorks2022
user: {env: AW_SQLSERVER_USER}
password: {env: AW_SQLSERVER_PASSWORD}
```

```yaml
# pipelines/sales/sales_territory.yaml
source: aw_sqlserver
table: Sales.SalesTerritory
target: sales.sales_territory
strategy: full
```

## Read the refusal

1. Run `scoot doctor` in the project's folder. It tests every connection without a run.

   ```
   scoot doctor
   ```

2. Find the lines of `environment_connects` and `source_connects`. A refused certificate fails the check with Go's reason, which starts `x509:`, and then advice that names only what can help under the settings in force:

   ```
   FAILED   source_connects aw_sqlserver: could not connect to the SQL Server at erp-sql.example.internal:1433: it presented a certificate scoot does not accept: x509: certificate signed by unknown authority. Give scoot the CA that issued the server's certificate, in the file SSL_CERT_FILE names or in certificate; or set trust_server_certificate: true to accept the certificate without verifying it
   ```

3. Match the reason to its fix:

   | The reason says | Do this |
   |---|---|
   | `certificate signed by unknown authority` | [Supply the CA](#supply-a-ca-bundle) |
   | `certificate is valid for <names>, not <host>` | [Name the host the certificate was issued for](#name-the-host-the-certificate-was-issued-for) |
   | `doesn't contain any IP SANs` | The server was reached by an address and the certificate names none. If it names a host, [name that host](#name-the-host-the-certificate-was-issued-for); if it names none, it is the next row. The server's administrator knows which: the certificate SQL Server makes for itself, when none was installed, names none. To see for yourself, set `host_name_in_certificate` to any name and run `doctor` again: the refusal then lists the certificate's names, or says `not valid for any names` |
   | `not valid for any names` or `relies on legacy Common Name field` | [Pin the certificate](#pin-a-certificate-that-has-no-names), or [trust it unchecked](#trust-a-certificate-without-checking-it) |
   | No `x509:` reason at all | [A refusal with no `x509:` reason](#a-refusal-with-no-x509-reason) |

Every command that connects fails with the same reason after `could not connect to the SQL Server at`, or says that the server refused the login. A run that can't reach the environment ends with `environment_unreachable` and that reason, so you can read the refusal from a failed run's log as well.

## Supply a CA bundle

The image ships only public CAs. For a server whose certificate a private CA signed, give scoot the CA's file.

1. Mount the CA bundle in the container, **readable by user 65532**, and set `SSL_CERT_FILE` to its path there. That is the user the image runs as, and it is neither you nor root: a file that only its owner can read fails the check below, and `chmod o+r` mends it.

   ```sh
   docker run --rm --env-file /etc/scoot/prod.env \
     -v /etc/pki/corp-ca.pem:/certs/ca.pem:ro -e SSL_CERT_FILE=/certs/ca.pem \
     -v /srv/adventure_works:/project:ro ghcr.io/druarnfield/scoot:0.3.1 doctor
   ```

2. Look for the `ca_bundle` check, which says whether scoot could read the file and how many certificates it holds:

   ```
   ok       ca_bundle /certs/ca.pem: SSL_CERT_FILE: readable; holds 1 certificate
   ```

   It fails when the path does not exist, is unreadable by the user scoot runs as, or the file holds no certificate.

3. Give the other commands the same `-v` and `-e`. If you made `scoot` a [short name](install-scoot.md#give-the-image-the-other-pages-commands) for the `docker run` line, put them there.

`SSL_CERT_FILE` names the CA file scoot reads in place of the system's bundle file. Scoot also reads the system's certificate directories, so in the image the public CAs stay trusted beside the CAs in your file. `SSL_CERT_DIR` names directories to read in place of the system's.

If you'd sooner not set a variable, there are two other ways:

- Build a derived image that carries the bundle.
- Name the CA file in one connection's `certificate`, and mount it readable by user 65532, too. It is then the only CA file that connection is checked against.

```yaml
# part of a source file
certificate: /certs/ca.pem
```

With `certificate` set, a file that holds the wrong CA, or no certificate at all, is not an error of its own. The connection is still refused with `certificate signed by unknown authority`, so check what the file holds.

With the Linux binary the same two variables work, and the file needs to be readable only by the user who runs scoot. A CA already in the system's trust store needs no variable.

On Windows a private CA goes in the Windows certificate store, among the trusted root certificates, and scoot then needs no variable. `SSL_CERT_FILE` and `SSL_CERT_DIR` work there too, and are read in place of the store. With either one set, a CA that only the store holds is not trusted.

## Name the host the certificate was issued for

A server reached by an alias or an address, whose certificate names it otherwise, needs the name on the certificate. Set `host_name_in_certificate` in the environment or the SQL Server source, whichever connection was refused, to a variable that holds the name:

```yaml
# part of a source file
host_name_in_certificate: {env: AW_SQLSERVER_CERTIFICATE_NAME}
```

The refusal lists the names the certificate has, as `certificate is valid for sql01.example.internal, not erp-sql.example.internal` does. Use one of them.

## Pin a certificate that has no names

A certificate with no subject alternative name can't be matched by name. `host_name_in_certificate` cannot help, because Go checks a name against the alternative names only and never against the common name.

Put the server's certificate in a file and name it in `server_certificate`, which still proves it is that server:

```yaml
# part of a source file
server_certificate: /certs/sql01.pem
```

The lasting fix is to have the certificate reissued with an alternative name.

Don't pin SQL Server's self-signed fallback certificate, the one a server presents when no certificate was installed. It is made afresh each time the server starts, so a pin holds only until then. If the pinned certificate is no longer the one presented, scoot says so:

```
FAILED   source_connects aw_sqlserver: could not connect to the SQL Server at erp-sql.example.internal:1433: the certificate it presented is not the one server_certificate names. If the server's certificate was replaced, put the new one in that file
```

## Trust a certificate without checking it

`trust_server_certificate: true` accepts any certificate. The session is still encrypted, but nothing proves which server is at the other end. It is the way to reach a server that presents SQL Server's self-signed fallback certificate, and on a source it goes at the top of the source's file:

```yaml
# part of an environment
trust_server_certificate: true
```

A SQL Server 2017 can make itself a certificate with a negative serial number, which Go refuses by default. Scoot is built to accept one, so such a server is reached as before, with `trust_server_certificate: true`.

## Check that the connection is made

1. Run `scoot doctor` again. Both checks pass, and `environment_connects` names the server, the login and the database it reached:

   ```
   ok       environment_connects prod: connected to warehouse.example.internal:1433 as scoot_loader, database landing_zone
   ok       source_connects aw_sqlserver: connected and answered a query
   ```

2. Run the pipeline, and look for the line that says it succeeded:

   ```
   scoot run
   ```

   ```
   2026-12-29T10:32:47Z INFO sales_territory succeeded: created landing_zone.sales.sales_territory with 10 rows in 913 ms
   ```

`environment_connects` and `source_connects` also say which setting is in force when a session is not fully encrypted (`encrypt: disable` or `optional`). That is information, and the check passes.

## A refusal with no `x509:` reason

Four refusals have no `x509:` reason, and scoot words them by the setting in force:

- **The certificate is not the one `server_certificate` names.** If the server's certificate was replaced, put the new one in the file.
- **`encrypt: disable`** to a server that forces encryption: leave `encrypt` out.
- **`tls_min`** above what the server offers: set a lower one or leave it out.
- **`encrypt: strict`** to a server that has no TDS 8, or no certificate set up for it: leave `encrypt` out.

The lowest TLS version is Go's default, 1.2, unless `tls_min` says otherwise. An old instance that cannot speak it needs `tls_min: 1.0` or `1.1`.

**`encrypt: strict`** to SQL Server 2022 as first released, build 16.0.1000.6, is not refused when connecting, and scoot does not word it. The connection is made and the run then fails with `state_unwritable` and SQL Server error 8005, "The incoming tabular data stream (TDS) remote procedure call (RPC) protocol stream is incorrect". That build refuses every procedure call under TDS 8, and a run starts with one.

It is Microsoft's known issue "RPC calls fail with `Encrypt=Strict`", fixed from build 16.0.1050.5 (KB5021522) and in every cumulative update. Update the server, or leave `encrypt` out until it is.

## Related

- [Encrypting a SQL Server connection](../reference/sqlserver-encryption.md): the six keys, their values and what `validate` refuses, and [what scoot gives the driver](../reference/sqlserver-encryption.md#what-scoot-gives-the-driver).
- [The environment's connections](../reference/environment-connections.md) and [Operating a SQL Server source](../reference/operating-a-sqlserver-source.md): what scoot sets on each connection.
- [What is tested](../reference/what-is-tested.md#a-connection-to-sql-server-over-tls): which servers and settings this was tested against.
