# Connect to Oracle over TCPS

For the operator whose Oracle source is reached over TCPS: where a private CA goes, what the certificate must name, and what a refusal means. Words in **bold** are defined in the [glossary](../../GLOSSARY.md).

An Oracle connection is as the server and the author's settings make it. With no encryption key on the source it is plain TCP, and native network encryption and data integrity are on only if the server asks for them. The keys are in [Encrypting an Oracle connection](../reference/oracle-source.md#encrypting-an-oracle-connection). `doctor`'s `source_connects` says which setting is in force when a connection is not sure to be encrypted; that is information, and the check passes.

With `tcps: true` the server's certificate is checked against the CAs scoot trusts and against the source's `host`:

- **A private CA** goes in the file `SSL_CERT_FILE` names, as in [Supplying a CA bundle](connect-to-a-sql-server-whose-certificate-is-refused.md#supplying-a-ca-bundle), or in a wallet: mount a directory that holds an auto-login `cwallet.sso`, **readable by user 65532**, and name it in `wallet`. The wallet's certificates replace the system's CAs and `SSL_CERT_FILE` for that source.
- A wallet that holds no certificate changes nothing: the system's CAs are used.
- **The name must match.** The certificate needs an alternative name equal to `host`, with a wallet too. Oracle has no `host_name_in_certificate`: write `host` as the certificate names it.
- **A certificate with only a common name** and no alternative names is refused. Only `trust_server_certificate: true` reaches that server.
- **"The server closed the connection during the handshake"** with `tcps: true` most often means that `port` is the listener's TCP port.

`ORA-12660` is the server refusing the level `native_encryption` or `data_integrity` asked for. Scoot reports it as could not connect and names both keys' values.
