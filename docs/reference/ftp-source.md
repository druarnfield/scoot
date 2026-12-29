# An ftp source

For the person who writes a project's files: every key of a source file of type `ftp`, how its connection is encrypted and what its server lists.

| Key | Values | Rule |
|---|---|---|
| `host` | a name or an address | Compulsory |
| `port` | a number | Default 21, or 990 under `encrypt: implicit` |
| `user` | a login | Compulsory. A server that takes anyone is `user: anonymous`, with any password |
| `password` | `{env: NAME}` | Compulsory. A secret |
| `root` | a folder on the server | Compulsory. The folder the files are under, as the server names it: `/outgoing/orders`, or a path from the login's own folder with no `/` first |
| `encrypt` | `explicit`, `implicit`, `disable` | Default `explicit`: scoot asks for TLS with `AUTH TLS`, and the connection fails if the server has none. `implicit` is TLS from the first byte. `disable` is plain FTP: anyone on the way can read the password and the files |
| `trust_server_certificate` | `true`, `false` | Default `false`. `true` encrypts and does not check the certificate |
| `host_name_in_certificate` | a host name | Checks the certificate against this name instead of `host` |
| `certificate` | a path ending `.pem` or `.der` | A CA file to check the certificate against, in place of the machine's own CAs |
| `tls_min` | `1.0`, `1.1`, `1.2`, `1.3` | The oldest version of TLS to take. Default 1.2 |

```yaml
# sources/carrier_ftp.yaml
type: ftp
host: ftp.carrier.example
user: {env: CARRIER_FTP_USER}
password: {env: CARRIER_FTP_PASSWORD}
root: /outgoing/orders
```

- **The files are encrypted whenever the login is.** Under `explicit` and `implicit` alike each listing and each file comes over TLS, and each of those connections resumes the TLS session of the login, which some servers demand.
- **The last four keys need TLS.** `validate` refuses each of them under `encrypt: disable`. It also refuses `certificate` or `host_name_in_certificate` beside `trust_server_certificate: true`, which checks the certificate against nothing.
- **Passive mode only.** The server opens a port for each listing and each file, and scoot connects to it, on the address it reached the server at.
- A firewall must let scoot through to the server's passive ports as well as to `port`: where it does not, the login works, and listing the root fails with a message that names the port.
- **A server without `MLSD` gives no time an age can be counted from.** `MLSD` is the listing whose times are to the second and in UTC. Without it scoot reads the older `LIST`, whose times are to the minute, or to the day once a file is about six months old, in a time zone the server does not state. Scoot records the time as if it were UTC, so `modified_at` in the list of loaded files is then the server's own clock and may be hours off. Loading works all the same: a file whose listed time moves is fetched once and compared by its bytes. [`settled_for`](file-patterns.md#a-file-still-being-written) does not: `plan` blocks the pipeline and a run fails with `settling_time_unknown`. `scoot doctor` says whether the server offers `MLSD`.
- **Only files are listed.** A link is passed over, to a file or to a folder, because a listing does not say what it leads to: write the pattern for the file itself.
- A line of a listing that scoot cannot read fails the pipeline run and is shown in the message, since a data file may be behind it.
- **A name that starts with `.` may not be listed at all.** Many servers leave such names out unless they are set up to give them.
- **Each data file is fetched whole before any is read,** as from an `sftp` source: [File sources](operating-file-sources.md) says where and how much room it takes.

`scoot doctor` connects, logs in and lists the root without a run.

[Read data files from SFTP, FTP or S3](../how-to/read-data-files-from-sftp-ftp-or-s3.md) has the steps from a source file to a run.
