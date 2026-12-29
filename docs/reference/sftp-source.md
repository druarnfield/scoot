# An sftp source

For the person who writes a project's files: every key of a source file of type `sftp`, how it logs in and how it checks the server's key.

| Key | Values | Rule |
|---|---|---|
| `host` | a name or an address | Compulsory |
| `port` | a number | Default 22 |
| `user` | a login | Compulsory |
| `root` | a folder on the server | Compulsory. The folder the files are under, as the server names it: `/outgoing/orders`, or a path from the login's own folder with no `/` first |
| `password` | `{env: NAME}` | The login's password. A secret |
| `private_key` | `{env: NAME}` | The text of a private key, in the OpenSSH or a PEM form, with its line breaks. Never a path. A secret |
| `private_key_passphrase` | `{env: NAME}` | The passphrase of an encrypted `private_key`. A secret |
| `host_key` | one line, or a list of them | The server's public key as `known_hosts` and `ssh-keyscan` write it without the host: its type, then the key. A list is for a server with several keys, or one whose key is about to change |
| `known_hosts` | a path | A `known_hosts` file on scoot's machine that names the host |
| `trust_host_key` | `true` | The server's key is not checked: anyone who can stand between scoot and the server can read the login and the files |

```yaml
# sources/supplier_drop.yaml
type: sftp
host: sftp.supplier.example
user: {env: SUPPLIER_DROP_USER}
root: /outgoing/orders
private_key: {env: SUPPLIER_DROP_KEY}
host_key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMadeUpForTheGuideAndNoServersKeyAtAll00000
```

- **One login.** `validate` refuses a source with both `password` and `private_key`, one with neither, and `private_key_passphrase` without `private_key`. Each of the three is a reference to a variable: a secret written in the file is refused.
- **One check of the host key.** `validate` refuses a source with none of `host_key`, `known_hosts` and `trust_host_key: true`, and one with more than one of them. `trust_host_key: false` says nothing, and is refused where it stands alone.
- **The variable holds the key itself,** every line of it. A key that reached the variable on one line, as some secret stores and `.env` files leave it, is refused at login with a message that says so, and so is an encrypted key with no `private_key_passphrase`.
- **Scoot asks the server for a key of the types you gave,** so a server with an RSA key and an Ed25519 key presents the one `host_key` or `known_hosts` holds. When the key it presents is not one of them, the message shows the key it presented and its type; compare it with what the server's owner gives you before you write it into the source.
- **Each data file is fetched whole before any is read,** to a copy on scoot's machine that is deleted when the extract ends: [File sources](operating-file-sources.md) says where and how much room it takes.
- **A link on the server** to a file is listed as that file.
- A link to a folder is not followed.

`scoot doctor` connects, logs in and lists the root without a run.

[Read data files from SFTP, FTP or S3](../how-to/read-data-files-from-sftp-ftp-or-s3.md) has the steps from a source file to a run.
