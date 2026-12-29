# An s3 source

For the person who writes a project's files: every key of a source file of type `s3`, for S3 or for a store that speaks its protocol.

| Key | Values | Rule |
|---|---|---|
| `bucket` | a bucket's name | Compulsory. The name alone, with no folder |
| `root` | a folder in the bucket | Optional: without it the root is the bucket. Written from the bucket, with no `/` first: `exports/daily` |
| `region` | a region's name | Compulsory, always: scoot picks none. A store of your own has one too, often `us-east-1`, and may refuse another |
| `endpoint` | a URL | The address of a store that is not S3 itself: `https://` or `http://`, the host and, where it has one, the port, and nothing after them. The scheme says whether the connection is encrypted |
| `path_style` | `true`, `false` | Default `false`: the bucket is asked for at a host name of its own, `example-archive.store.example`, as S3 serves it. `true` asks for it in the URL's path, which most stores of your own need. Scoot never guesses it from `endpoint` |
| `access_key_id` | a key's id | Compulsory. Treated as a `user` is: a literal or a reference, and it may be printed |
| `secret_access_key` | `{env: NAME}` | Compulsory. A secret |
| `session_token` | `{env: NAME}` | For a temporary key. A secret |
| `trust_server_certificate` | `true`, `false` | Over HTTPS. `true` encrypts and checks no certificate |
| `host_name_in_certificate` | a name | Over HTTPS. The name the certificate must hold, where it is not the endpoint's host |
| `certificate` | a path ending `.pem` or `.der` | Over HTTPS. A CA file on scoot's machine, which replaces the system's CAs |
| `tls_min` | `1.0`, `1.1`, `1.2`, `1.3` | Over HTTPS. The lowest TLS version taken. Default 1.2 |

A bucket, or a folder in one, on S3 or on a store that speaks its protocol.

```yaml
# sources/archive.yaml
type: s3
bucket: example-archive
root: exports/daily
region: eu-west-2
access_key_id: {env: ARCHIVE_KEY_ID}
secret_access_key: {env: ARCHIVE_SECRET}
```

**This first form is not tested.** With `endpoint` left out it asks Amazon's S3 for the bucket in the host name. That form has never read a file, and nor has Amazon's S3 itself: every `s3` test that reads a file runs against Versity Gateway in a container, with `endpoint` set and `path_style: true`, as in the example below. Try yours with `scoot doctor` and `scoot preview` before you rely on it. [What is tested](what-is-tested.md#what-is-tested-of-file-sources).

```yaml
# sources/store.yaml: a store of your own, by its URL
type: s3
bucket: example-archive
region: us-east-1
endpoint: https://store.example:7070
path_style: true
access_key_id: {env: STORE_KEY_ID}
secret_access_key: {env: STORE_SECRET}
certificate: /etc/scoot/store-ca.pem
```

- **The keys in the source file are the only credential.** Scoot reads no AWS profile, no `AWS_…` variable, no single sign-on and no role of the machine it runs on, and no proxy from the environment. A source file with a wrong secret fails on a machine whose own profile would have worked.
- **Each of the two secrets is a reference to a variable.** `validate` refuses one written in the file. It also refuses a source without `region`, an `endpoint` that is not such a URL, a `bucket` with a `/` in it and a `root` that starts with one.
- **The four certificate keys mean what they mean for a SQL Server source** ([Encrypting a SQL Server connection](sqlserver-encryption.md)). `validate` refuses each of them under an `http://` endpoint, which has no certificate, and `trust_server_certificate: true` beside `host_name_in_certificate` or `certificate`. Without `endpoint` the connection is to S3 over HTTPS, and they apply.
- **`path_style: false` against a store that wants `true` fails,** and the message says so: the store's name for the bucket does not resolve, its certificate does not hold that name, or it answers with something that is not the bucket's listing.
- **A folder is only a part of a name.** A bucket has no folders, so a `root` that holds nothing and a `root` that was mistyped look the same: `doctor` passes on both, and a run finds no matching file.
- An object whose name ends in `/` stands for a folder and is no data file.
- **Each data file is fetched whole before any is read,** as for an `sftp` source.
- The fetch asks the store for the object by the ETag its listing gave, so an object replaced between the listing and the fetch fails the pipeline run as a file that changed while it was fetched.
- The ETag is kept with the loaded file, and an object whose ETag differs from the one kept is fetched and hashed like one whose size or time differs.
- **Scoot checks the bytes that arrive against the checksum the store holds** for the object, where it holds one of the whole object. An object uploaded in parts has none of its whole, and is not checked this way.
- **[`settled_for`](file-patterns.md#a-file-still-being-written) only delays the load.** A bucket lists an object once its upload is whole, so there is no half-written file to wait out. `plan` and the run warn (`settled_for_no_effect`).

`scoot doctor` lists the root with the keys, without a run, and names the step that failed.

[Read data files from SFTP, FTP or S3](../how-to/read-data-files-from-sftp-ftp-or-s3.md) has the steps from a source file to a run.
