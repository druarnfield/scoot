# How does a Windows process log in to SSAS as its own account over TCP?

Research for [issue #545](https://github.com/druarnfield/scoot/issues/545), a ticket on the map in [issue #544](https://github.com/druarnfield/scoot/issues/544). Researched 2027-01-01.

I read specifications, Microsoft's documentation and source code. **Nothing here was run on Windows**, against SSPI or against Analysis Services. The one thing run was a build of `alexbrainman/sspi` for Windows without cgo, on Linux. Each claim is marked:

- **[doc]** read in a primary source, which is named;
- **[code]** read in source code, in this repository or at the commit given;
- **[inferred]** my reasoning from the above, not observed;
- **[test]** only a run on Windows can settle it.

Out of scope, as the ticket says: Kerberos from Linux, and the project file's key (issue #552 decides that).

## Answer

A Windows process logs in as its own account by asking SSPI for the **default credential** of the process (`AcquireCredentialsHandle` with no identity), then running `InitializeSecurityContext` in a loop and carrying each token in the `Authenticate` loop scoot already has. Once the context is complete, SSPI's `EncryptMessage` and `DecryptMessage` seal and unseal each frame. No password, no session key and no sequence number ever reaches scoot.

scoot's client is already shaped for it. The `mechanism` and `sealer` interfaces of `internal/xmla` take one more implementation, in a file built only for Windows. What has to be added:

1. **An SSPI mechanism**, about 150 to 250 lines: the calls into `secur32.dll`, the loop, and a check that the finished context has confidentiality.
2. **An SSPI sealer**: `EncryptMessage` with a token buffer and a data buffer gives the two halves of the [MS-SSAS] 2.1.3 frame directly.
3. **A target name** (SPN) built from the host and the instance name: `MSOLAPSvc.3/<host>` or `MSOLAPSvc.3/<host>:<instance>`.
4. **Releasing the context** when the connection closes. Neither interface has a way to do that today.
5. Possibly **a looser end to the login loop**, if the server has the last word of the handshake under Negotiate. [test]

The package to ask for is **Negotiate**. It is what Microsoft's clients use by default, it chooses Kerberos when a domain and an SPN allow it, and it falls to NTLM otherwise, which is what the `windows-2022` runner will show.

The Go route is the one scoot's copy of go-mssqldb already takes: `syscall.NewLazyDLL("secur32.dll")`, no cgo. Its code cannot be shared as it is, because it does the handshake only and keeps its handles private. Two routes fit: scoot's own calls through the standard library's `syscall` (no new dependency, and the import rule of `internal/xmla` holds as written), or `github.com/alexbrainman/sspi` (BSD-3-Clause, no dependencies, builds with `CGO_ENABLED=0`).

The runner can prove the whole NTLM path, in both server modes and through a named instance. It cannot prove anything about Kerberos, SPNs, a domain account or a server on another machine.

## 1. The package and the target name

### What the server expects

- **[doc]** [MS-SSAS] 3.2.2: "To use an authenticated or encrypted connection using TCP, both the client and server MUST use GSS-API [RFC4178]. … This exchange of security tokens continues back and forth until GSS-API reports completion or error." RFC 4178 is SPNEGO, which on Windows is the Negotiate package. The tokens travel in base64 in `Authenticate/SspiHandshake` (3.1.4.1).
- **[doc]** The spec's own example trace carries a raw NTLMSSP token, not SPNEGO (found in the earlier research on branch `research/fork-claims-against-specs`, row 39).
- **[code]** scoot sends raw NTLMSSP tokens today and SSAS 2022 accepts them: the live suite logs in so on every run of `.github/workflows/ssas.yml`.
- **[doc]** The server has a property `Security\SecurityPackageList`: "a comma-separated list of SSPI packages used by the server for client authentication" ("Analysis Services security properties"). No default is given there.
- **[doc]** The client libraries have a connection string property `SSPI`: "Explicitly specifies which security package to use for client authentication when Integrated Security is set to SSPI. … Valid values are: Negotiate, Kerberos, NTLM, Anonymous User. If this property isn't set, all packages will be available to the connection." `Integrated Security=SSPI` "is the default value for TCP connections, allowing NTLM, Kerberos, or Anonymous authentication" ("Connection string properties").
- **[doc]** "For connections that specify `SSPI=Negotiate`, NTLM is the backup authentication subsystem used when a Kerberos domain controller is not available" ("Authentication methodologies supported by Analysis Services").
- **[inferred]** The server accepts with a Negotiate acceptor, which takes SPNEGO, raw Kerberos and raw NTLM alike. So a client may use any of the three packages. The spec, the client property and the accepted raw NTLM all fit that and nothing contradicts it.

### What Negotiate does with the target name

- **[doc]** "Negotiate selects Kerberos unless one of the following conditions applies: It can't be used by one of the systems involved in the authentication. The calling app didn't provide sufficient information to use Kerberos." To allow Kerberos the client must give an SPN, a UPN or a NetBIOS account name as the target name. "Otherwise, Negotiate always selects the NTLM security provider" ("Microsoft Negotiate").
- **[doc]** `InitializeSecurityContext (Negotiate)`, `pszTargetName`: "the service principal name (SPN) or the security context of the destination server. Applications must supply a valid SPN to help mitigate replay attacks."
- **[inferred]** With an SPN and a domain account, Negotiate tries Kerberos. When the KDC knows no such SPN, it falls to NTLM. When the SPN exists but is registered to the wrong account, Kerberos is chosen, the server cannot read the ticket, and the login fails with no fall to NTLM. Microsoft's page says as much in general terms: "If the SPN is non-existent, malformed, or duplicated, the connection will fail." Which of these a given domain shows is **[test]**.

### The SPN

All **[doc]**, from "SPN registration for an Analysis Services instance" unless another page is named.

- "The Analysis Services client libraries construct an SPN using the host name from the connection string and other well-known variables, such as the service class."
- The service class is `MSOLAPSvc.3`. The `.3` is the version of the XMLA-over-TCP protocol, not of the product.
- **Default instance:** `MSOLAPSvc.3/<host>`, for example `MSOLAPSvc.3/AW-SRV01.AdventureWorks.com`.
- **Named instance:** `MSOLAPSvc.3/<host>:<instance>`, for example `MSOLAPSvc.3/AW-SRV02.AdventureWorks.com:AW-FINANCE`. "The colon … typically used to provide a port number in standard SPN syntax, is used by Analysis Services to specify the instance name." A port is never part of it.
- The host is whatever the user wrote: administrators are told to register both the fully qualified name and the NetBIOS name, because "different client applications use different host name conventions". "Never create an SPN using the IP address."
- Analysis Services "never auto-registers its SPN at service startup". Under the default virtual account the SPN belongs to the machine account.
- "A default instance of Analysis Services listening on non-default port can only accept NTLM connections." For a named instance on a fixed port the client is told to "remove the port number, add the instance name, and let the application receive the port number through the SQL Server Browser service".
- **The Browser's own SPN** is `MSOLAPDisco.3/<host>`, with no instance and no port, on the machine account; it is needed "if you have an Analysis Services named instance" ("Configure Kerberos to use Power BI reports").

What follows for scoot:

- **[code]** `xmla.Config` holds exactly one of `Port` and `Instance`. With `Instance` the SPN can be built. With `Port` alone scoot cannot tell a default instance on another port from a named instance on a fixed port, so the only SPN it can build is the default instance's.
- **[inferred]** So a source declared with a port that belongs to a named instance would ask for the wrong SPN under Kerberos. Either the SPN is not registered and Negotiate falls to NTLM, or it is registered to another service account and the login fails. This is a fact for #552 to weigh, and not decided here.
- **[code]** scoot asks the Browser with one `Discover` in the clear and no login (`internal/xmla/lookup.go`), and the Multidimensional job of CI finds its named instance so. So scoot never authenticates to the Browser and needs no `MSOLAPDisco.3` name. **[inferred]** That SPN matters to Microsoft's clients, which do authenticate there under Kerberos.
- **[test]** Whether a host given as an IP address or as `localhost` needs an empty target name in place of an SPN.

### The credential

- **[doc]** `AcquireCredentialsHandle (Negotiate)`: `pAuthData` "can be NULL, which indicates that the default credentials for that security package must be used", and for `pszPrincipal` "a null string indicates that the process requires a handle to the credentials of the user under whose security context it is executing". `fCredentialUse` is `SECPKG_CRED_OUTBOUND`.
- **[doc]** ADOMD.NET does the same: with Windows integrated security it "uses the security identifier of the current process to establish identity" ("Establishing Secure Connections in ADOMD.NET").
- **[code]** scoot's copy of go-mssqldb does exactly this for SQL Server when the connection has no user (`third_party/go-mssqldb/integratedauth/winsspi/winsspi.go`, `InitialBytes`: a nil identity, package `"Negotiate"`).

## 2. The sealer

### What the frame wants

- **[doc]** [MS-SSAS] 2.1.3: `DATA_SIZE` (16 bits, little-endian), `TOKEN_SIZE` (16 bits, little-endian), `DATA` ("Encrypted data"), `TOKEN` ("Encryption token"). A block "can span multiple DIME records". Encryption or hashing "is negotiated at the time of authentication after which the client and server can use GSS-API to determine whether encryption or hashing is enabled".
- **[doc]** [MS-SSAS] 3.2.4: "If encryption is enabled, encrypt the message using GSS-API. The message can be divided into multiple encryption data blocks."
- **[doc]** The spec says nothing more of the token: not its size, not its layout, not sequence numbers. Those belong to the package.
- **[code]** The frame has no field for padding, so `appendSealed` refuses a sealer whose ciphertext is not as long as its plaintext (`internal/xmla/frame.go`).
- **[doc]** The server's `DataProtection\RequiredProtectionLevel` is 1 by default: "Encryption required". Value 2 allows "clear-text requests … but only with signatures". The clients' default is `Pkt Privacy`, "signed encryption".
- **[code]** scoot refuses any context without confidentiality (`newNTLMSealer`). An SSPI sealer should keep that rule: signing alone ("hashing", `MakeSignature`) is a mode the spec allows and scoot does not offer.

### What SSPI gives

- **[doc]** `InitializeSecurityContext`: `ISC_REQ_CONFIDENTIALITY` is "Encrypt messages by using the EncryptMessage function", `ISC_REQ_INTEGRITY` is "Sign messages and verify signatures". "The caller is responsible for determining whether the final context attributes are sufficient. If, for example, confidentiality was requested, but could not be established, some applications may choose to shut down the connection immediately." The flags are read from `pfContextAttr`, and only after the last call.
- **[doc]** `SecPkgContext_Sizes`, from `QueryContextAttributes(SECPKG_ATTR_SIZES)` on the finished context: `cbSecurityTrailer` is the "size of the security trailer to be appended to messages", `cbBlockSize` the "preferred integral size of the messages … Messages other than this block size can be padded", `cbMaxSignature` the most `MakeSignature` produces.
- **[doc]** `EncryptMessage` encrypts the `SECBUFFER_DATA` buffer "in place, overwriting the original contents". Microsoft's sample for Kerberos passes three buffers: `SECBUFFER_TOKEN` of `cbSecurityTrailer` bytes, `SECBUFFER_DATA`, and `SECBUFFER_PADDING` of `cbBlockSize` bytes ("SSPI/Kerberos Interoperability with GSSAPI"). The pages for NTLM, Kerberos and Negotiate all say "Applications that do not use SSL must supply a SecBuffer of type SECBUFFER_PADDING."
- **[doc]** Both protocol documents model this call as one that returns the data and the token apart:
  - [MS-NLMP] 3.4.6, `GSS_WrapEx`: the output is the message buffers, encrypted where asked, and a separate `signature`.
  - [MS-KILE] 3.4.5.4.1, `GSS_WrapEx` for AES: "The RRC field is chosen such that all the data can be encrypted in place. … the token buffer contains the header with the rotated H1 that is placed before the encrypted confounder". For RC4-HMAC: "The data … is encrypted in place."
- **[inferred]** So `EncryptMessage` with `[TOKEN, DATA]` produces the frame's two halves as they are: `DATA` is the data buffer, still as long as the plaintext, and `TOKEN` is the token buffer cut to the length SSPI wrote back. The client writes the two sizes and sends data first, token second. `DecryptMessage` takes the same two buffers back. This is **[inferred]** and not **[doc]** because [MS-SSAS] never names the SSPI buffers. It is well supported: the server is a Windows program using the same package, and the earlier research recorded that Microsoft's own client seals with a token and data buffer pair (branch `research/kerberos-seam`).

### Under each package

| | NTLM (raw, or chosen by Negotiate) | Kerberos (raw, or chosen by Negotiate) |
|---|---|---|
| Token | 16 bytes: version, 8-byte checksum, sequence number ([MS-NLMP] 2.2.2.9.1) **[doc]**. scoot's Go sealer builds the same and SSAS accepts it **[code]** | AES: header, rotated checksum and filler, encrypted confounder ([MS-KILE] 3.4.5.4.1) **[doc]**; 76 bytes by the arithmetic of the earlier research **[inferred]**. RC4-HMAC: an RFC 4757 header **[doc]** |
| Data | RC4, same length **[doc]** | Encrypted in place, same length **[doc]** |
| Padding buffer | Expected to come back empty **[inferred]** | Expected to come back empty for AES and RC4, which is why Windows sets EC to 16 **[inferred]** |
| Sequence numbers | One per direction, kept in the context ([MS-NLMP] 3.4.4) **[doc]** | From the authenticator and the AP-REP, kept in the context (RFC 4121) **[doc]** |
| Who owns the keys | SSPI | SSPI |

- **[doc]** `MessageSeqNo`: "The sequence number that the transport application assigned to the message. If the transport application does not maintain sequence numbers, this parameter must be zero."
- **[inferred]** scoot passes 0 and keeps no counter. For a connection-oriented context the package counts for itself, which is what Microsoft's own sample does ("no sequence number").
- **[doc]** One thread may encrypt while another decrypts on one context; two may not encrypt at once. **[code]** A `Conn` is not safe for concurrent use, so this holds already.
- **[doc]** [MS-SPNG] 3.2.5.1: when Negotiate chooses NTLM and exchanges a `mechListMIC`, the RC4 state is put back so that "the RC4 key state [is] the same for the mechListMIC and for the first message signed by the application". **[inferred]** This is a trap for anyone who does SPNEGO in Go over scoot's own NTLM sealer. Under SSPI it is Windows' business, and it is the reason an SSPI-made context must be sealed by SSPI and never by `ntlmSealer`.

### The chunk size

- **[doc]** [MS-SSAS] sets only the 16-bit size fields.
- **[code]** scoot cuts at 2888 bytes, "the reference client's size" (`ntlmMaxChunk`). **[inferred]** 2888 is the NTLM package's `cbMaxToken`, which fits the earlier record that the reference client uses `min(cbMaxToken, 65535)`. Under Negotiate or Kerberos that figure would be far larger.
- **[inferred]** Any size up to 65535 is within the spec, and 2888 is already proven against SSAS, so an SSPI sealer can keep 2888 whatever the package. Whether a larger chunk is faster is a question for the reader measurement, not this ticket.

### Where the login loop may need to change

`Conn.login` (`internal/xmla/login.go`) maps onto SSPI cleanly:

| `InitializeSecurityContext` returns **[doc]** | `mechanism.Next` returns |
|---|---|
| `SEC_I_CONTINUE_NEEDED`: "send the output token to the server and wait for a return token. … The output token can be empty." | the token, `done` false |
| `SEC_E_OK`: no further call; "if the function returns an output token … that token must be sent to the server" | the token if any, `done` true |
| `SEC_I_COMPLETE_NEEDED`, `SEC_I_COMPLETE_AND_CONTINUE` | the same two, after `CompleteAuthToken` |

The loop already handles a mechanism that finishes on reading the server's token with nothing left to send, which is Kerberos with mutual authentication. Two of its checks were written for raw NTLM and may not hold under Negotiate **[test]**:

- When the mechanism is done and has sent its last token, the loop requires the server's reply to carry an **empty** token. Under SPNEGO the acceptor may answer with a final token of its own.
- When the mechanism is not done, the loop feeds it the server's token even if that token is empty. Under SPNEGO with NTLM, the client may still be waiting when the server, which is finished, sends nothing.

Both are settled by one traced login on the runner. Neither changes the interfaces.

## 3. The Go route to SSPI

### How scoot's copy of go-mssqldb does it

All **[code]**, `third_party/go-mssqldb/integratedauth/winsspi/`.

- `syscall.NewLazyDLL("secur32.dll")`, then `InitSecurityInterfaceW`, which returns the table of function pointers; each is called with `syscall.Syscall9` or `Syscall12`. No cgo and no import outside the standard library and the driver itself.
- Package `"Negotiate"`, `SECPKG_CRED_OUTBOUND`, a nil identity when the connection has no user.
- Flags: `ISC_REQ_CONFIDENTIALITY | REPLAY_DETECT | SEQUENCE_DETECT | CONNECTION | DELEGATE`. The target is the driver's `ServerSPN`.
- It calls `AcquireCredentialsHandle`, `InitializeSecurityContext`, `CompleteAuthToken`, `DeleteSecurityContext` and `FreeCredentialsHandle`, and nothing else. It never reads the returned context flags, never calls `QueryContextAttributes` for sizes, and never calls `EncryptMessage`: TDS protects its stream with TLS, so the driver needs the handshake alone.
- Licence: BSD-3-Clause (`third_party/go-mssqldb/LICENSE.txt`; ADR 0019).

### Can the XMLA client share it?

No, not as it is. **[code]**

- The handles are the unexported fields `cred` and `ctxt` of `winsspi.Auth`, and the function table is the unexported `sec_fn`. Nothing outside the package can seal with a context it made.
- `internal/xmla` may import "the standard library and Azure/go-ntlmssp only" (`internal/imports_test.go`; spec #123), so that it can be lifted into a module of its own. Importing the driver would break that and would tie the XMLA client to the SQL Server driver.
- The copy is held to upstream plus one added file (ADR 0014, ADR 0019), so exporting its handles is a change to an upstream file, which that rule turned down.

What is shared is the **technique**, which is proven in scoot's own `scoot.exe`: the Windows job of CI runs a pipeline under `authentication: windows` through this code (`cmd/scoot/exe_authentication_windows_test.go`).

### The two routes that fit

**A. scoot's own calls, through `syscall`.** A Windows-only file in `internal/xmla` that loads `secur32.dll` and declares the eight functions it needs: `AcquireCredentialsHandleW`, `InitializeSecurityContextW`, `CompleteAuthToken`, `QueryContextAttributesW`, `EncryptMessage`, `DecryptMessage`, `DeleteSecurityContext`, `FreeCredentialsHandle`.

- No new dependency, no licence to carry, and the import rule holds as written. **[code]**
- The standard library's `syscall` has none of these functions, and neither has `golang.org/x/sys/windows` at the version scoot pins (v0.51.0): I searched it for `InitializeSecurityContext` and found nothing. **[code]** So the declarations are scoot's to write either way.
- Size: the driver's handshake is about 300 lines with its constants and structures. Sealing adds two calls and one size query. **[inferred]** About 150 to 250 lines.
- Care needed **[inferred]**: the buffers SSPI writes to are named by pointers inside a structure, which the Go runtime does not keep alive for a system call on its own. They must be heap memory that is kept reachable across the call, as both libraries below do.

**B. `github.com/alexbrainman/sspi`.** Read at commit `7d374ff` (2025-09-20). **[code]**

- Licence BSD-3-Clause, "Copyright (c) 2012 The Go Authors". It has no tags, so a pin is a pseudo-version.
- Its `go.mod` requires nothing. It loads `secur32.dll` with `syscall.NewLazyDLL`. It built here with `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...`.
- The root package exports what a sealer needs: `AcquireCredentials`, `NewClientContext(cred, flags)`, `Context.Update`, `Context.Handle`, `Context.EstablishedFlags`, `Context.Sizes`, `EncryptMessage`, `DecryptMessage`, `CompleteAuthToken`.
- Its `negotiate` package is the convenient layer (`AcquireCurrentUserCredentials`, `NewClientContextWithFlags`, `Update`), but its `EncryptMessage` helper is **not** usable for this frame: it returns token, data and padding joined into one slice, and its `DecryptMessage` takes one `SECBUFFER_STREAM`. The frame wants the token and the data apart, so scoot would call the root package's `EncryptMessage` and `DecryptMessage` with its own buffers.
- Cost: a second dependency in a package meant to have one, and so an amendment to the import rule and its test.

**Not a route:** a pure-Go Negotiate. It would need a Kerberos client and the process's ticket cache or NTLM secret, neither of which Windows hands to a program. The point of SSPI is that Windows holds the credential.

Route A costs a little more code and no rule. Route B saves perhaps a hundred lines of declarations and costs a dependency. That choice is the spec's; nothing found here forces it.

### What `internal/xmla` would gain

- A `mechanism` built from a target name and nothing else, in a file with `//go:build windows`, and a stub elsewhere that refuses, as `internal/mssql/windowsauth_other.go` does for SQL Server. **[code]**
- A `sealer` that holds the context handle.
- A way to release the context and the credential handle on `Close` and on a failed `Open`. **[doc]** "the caller must eventually call the DeleteSecurityContext function on the returned handle, even if the call fails on a later leg of the authentication exchange." **[code]** Neither interface has a release today: the NTLM sealer holds only memory.
- A field of `Config` that says which login is wanted. `handshake` builds `ntlmMechanism` unconditionally today. **[code]**
- Optionally, the name of the package Windows chose (`QueryContextAttributes` with `SECPKG_ATTR_NEGOTIATION_INFO` or `SECPKG_ATTR_PACKAGE_INFO` **[doc]**), for `doctor`. The SQL Server login cannot say whether it was NTLM or Kerberos (`docs/reference/what-is-tested.md`, "whether Windows chose NTLM or Kerberos for the login" is not seen). **[code]**

The Linux login does not change: NTLM with a user and a password stays the one mechanism there.

## 4. What the `windows-2022` runner can test

The runner is a machine in no domain. SSAS 2022 is installed on it by `scripts/ssas-runner/setup.ps1` in each server mode: Tabular as the default instance on 2383, Multidimensional as the named instance `SCOOTMD` behind the Browser. The job runs as a local administrator, and the script makes two more local accounts. **[code]**

### Can be tested there

- **The whole login as the process's own account**, through Negotiate, ending in NTLM, since a local account has no KDC. **[inferred]** That it ends in NTLM can be checked by asking the context for its package.
- **The seal in both directions on real statements**, and the same rows as the password login and as ADOMD.NET, which the live suite already compares.
- **Both instance kinds**: a default instance by port and a named instance by name, so both forms of the target name are built and passed, even though NTLM does not check them against a directory.
- **The answers marked [test] above**: the sizes SSPI reports and whether the padding buffer comes back empty; who has the last word of the handshake; whether the server takes SPNEGO as well as raw NTLM (by asking for the `NTLM` package and for `Negotiate` in turn); whether a target name on a machine with no domain does any harm.
- **A login as the read-only account.** The job's own account is a local administrator. **[inferred]** The test binary can be started under the reader's credential with `Start-Process -Credential`, as `setup.ps1` already starts `databases.ps1` under the administrator's, and the process then has the reader as its default credential.
- **The mechanism and the sealer with no SSAS at all.** SSPI has both sides: a test can run `AcceptSecurityContext` in the same process and seal frames between the two contexts. That runs on any Windows runner, the `windows-2025` job of `pull-request.yml` included, with `CGO_ENABLED=0`. It can also check scoot's Go NTLM sealer against Windows' own.
- **That the Linux binary refuses** before it dials, as for SQL Server.

Two cautions. `ssas.yml` is pinned to `windows-2022` because `windows-latest` "has a tighter NTLM policy" for the password login; whether the SSPI login has the same limit is **[test]**. And client and server are the same machine, so what runs is NTLM to the local machine, which Windows may shorten **[inferred]**; the tokens of a login across a network are not seen.

### Cannot be tested there

- **Kerberos, in any part**: that Negotiate chooses it, the ticket request for `MSOLAPSvc.3/<host>` and `MSOLAPSvc.3/<host>:<instance>`, mutual authentication, the Kerberos token in the frame and its size, and that the data stays as long as the plaintext under AES.
- **SPN faults**: a missing SPN and the fall to NTLM, an SPN on the wrong account, a named instance addressed by port, a host given as an IP address or an alias.
- **A domain account**, a group that gives it its role, an account from a domain the server does not trust.
- **A server on another machine.**
- **A domain that refuses NTLM**, where only Kerberos would work. This is the risk the map already records for the Linux login; on Windows, Negotiate is what would get past it.
- **A scheduled task or a service as the account.**

These need a Windows machine in a domain and an SSAS instance with a registered SPN. Whether the Azure SSAS VM is in a domain is not established here: its notes (`docs/agents/ssas-vm.md`) give an NTLM account and say nothing of one, and I did not touch it. The SQL Server login is in the same position, and its page says so: "the maintainers have no Windows machine in a domain" (`docs/reference/what-is-tested.md`).

## Fact, inference and test, in one place

**Documented or read in code:**

- The handshake is GSS-API per RFC 4178, in `Authenticate/SspiHandshake`; the frame is `DATA_SIZE`, `TOKEN_SIZE`, `DATA`, `TOKEN`.
- Microsoft's clients default to integrated security over TCP with every package available; Negotiate falls to NTLM without a KDC.
- SSAS accepts raw NTLMSSP tokens (scoot's live suite).
- A NULL identity means the process's own credential.
- The SPN is `MSOLAPSvc.3/<host>` or `MSOLAPSvc.3/<host>:<instance>`, never a port; it is registered by hand; a default instance on another port is NTLM only; the Browser's is `MSOLAPDisco.3/<host>`.
- `EncryptMessage` encrypts the data buffer in place and writes a separate token; sizes come from `SECPKG_ATTR_SIZES`; a sequence number of zero is allowed.
- go-mssqldb reaches SSPI through `syscall` with no cgo, does the handshake only, and keeps its handles private. `alexbrainman/sspi` is BSD-3-Clause, has no dependencies and builds without cgo.
- `internal/xmla` may import the standard library and `Azure/go-ntlmssp` only.

**Inference:**

- The server accepts with Negotiate, so SPNEGO tokens work as raw NTLM does.
- `EncryptMessage` with a token buffer and a data buffer yields exactly what the server expects in a frame, for NTLM and for Kerberos.
- The padding buffer comes back empty, so the data keeps its length.
- Passing zero as the sequence number is right for both packages.
- A test binary started under another local account logs in as that account.

**Only a test on Windows can settle:**

- All five inferences above. The runner can settle each of them for NTLM, and none of them for Kerberos.
- Who sends the last token under Negotiate, and so whether `Conn.login`'s two strict checks stand.
- The sizes SSPI reports for the context SSAS accepts.
- Whether the tighter NTLM policy of newer runner images touches an SSPI login.
- Everything about Kerberos and SPNs, which needs a domain.

## Sources

Microsoft protocol documents:

- [MS-SSAS] 3.2.2 Authentication and Encryption: <https://learn.microsoft.com/en-us/openspecs/sql_server_protocols/ms-ssas/be84959b-ec40-4f5a-b18b-b271b0901668>
- [MS-SSAS] 2.1.3 Encryption: <https://learn.microsoft.com/en-us/openspecs/sql_server_protocols/ms-ssas/be97878a-81ba-46cc-bde1-0d2548cd7e05>
- [MS-SSAS] 3.2.4 Generating and Parsing Messages: <https://learn.microsoft.com/en-us/openspecs/sql_server_protocols/ms-ssas/efd2ef93-a6f2-4220-99a1-d963c9e5cb99>
- [MS-NLMP] 3.4.6 GSS_WrapEx() Call: <https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-nlmp/a06bfc2b-30fc-4483-b876-a9386f4808ed>
- [MS-KILE] 3.4.5.4.1 Kerberos Binding of GSS_WrapEx(): <https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-kile/e94b3acd-8415-4d0d-9786-749d0c39d550>
- [MS-SPNG] 3.2.5.1 NTLM RC4 Key State for MechListMIC and First Signed Message: <https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-spng/f38ae8e3-847d-4829-b933-5ac1911a00ba> (read as a search summary of the page, not the page itself)

SSPI:

- Microsoft Negotiate: <https://learn.microsoft.com/en-us/windows/win32/secauthn/microsoft-negotiate>
- AcquireCredentialsHandle (Negotiate): <https://learn.microsoft.com/en-us/windows/win32/secauthn/acquirecredentialshandle--negotiate>
- InitializeSecurityContext (Negotiate): <https://learn.microsoft.com/en-us/windows/win32/secauthn/initializesecuritycontext--negotiate>
- EncryptMessage (Negotiate), (NTLM), (Kerberos): <https://learn.microsoft.com/en-us/windows/win32/secauthn/encryptmessage--negotiate>, <https://learn.microsoft.com/en-us/windows/win32/secauthn/encryptmessage--ntlm>, <https://learn.microsoft.com/en-us/windows/win32/secauthn/encryptmessage--kerberos>
- SecPkgContext_Sizes: <https://learn.microsoft.com/en-us/windows/win32/api/sspi/ns-sspi-secpkgcontext_sizes>
- SSPI/Kerberos Interoperability with GSSAPI: <https://learn.microsoft.com/en-us/windows/win32/secauthn/sspi-kerberos-interoperability-with-gssapi>

Analysis Services:

- SPN registration for an Analysis Services instance: <https://learn.microsoft.com/en-us/analysis-services/instances/spn-registration-for-an-analysis-services-instance>
- Connection string properties: <https://learn.microsoft.com/en-us/analysis-services/instances/connection-string-properties-analysis-services>
- Authentication methodologies supported by Analysis Services: <https://learn.microsoft.com/en-us/analysis-services/instances/authentication-methodologies-supported-by-analysis-services>
- Establishing Secure Connections in ADOMD.NET: <https://learn.microsoft.com/en-us/analysis-services/adomd/multidimensional-models-adomd-net-client/connections-in-adomd-net-establishing-secure-connections>
- Analysis Services security properties: <https://learn.microsoft.com/en-us/analysis-services/server-properties/security-properties>
- Configure Kerberos to use Power BI reports (the Browser's SPN): <https://learn.microsoft.com/en-us/power-bi/report-server/configure-kerberos-powerbi-reports>

Code:

- This repository at `b11faf1`: `internal/xmla/login.go`, `ntlm.go`, `frame.go`, `xmla.go`, `lookup.go`; `internal/imports_test.go`; `internal/mssql/windowsauth*.go`; `cmd/scoot/exe_authentication_windows_test.go`; `third_party/go-mssqldb/integratedauth/winsspi/winsspi.go` and `auth_windows.go`; `.github/workflows/ssas.yml`; `scripts/ssas-runner/setup.ps1`; ADRs 0014, 0019 and 0028; `docs/reference/project-file.md` and `what-is-tested.md`.
- `github.com/alexbrainman/sspi` at `7d374ff0d59e135227dc613715b9403844c74288`: `sspi.go`, `syscall.go`, `negotiate/negotiate.go`, `internal/common/common.go`, `LICENSE`, `go.mod`.
- `golang.org/x/sys` v0.51.0, `windows/`, searched for SSPI functions.

Earlier research for the same client, each on its own branch: `research/kerberos-seam` (the two interfaces, the Kerberos token, the SPN), `research/pure-go-ntlm-sealing` (the NTLM seal), `research/fork-claims-against-specs` (raw NTLM in the spec's trace, sealing as negotiated), `research/ssas-on-github-actions-runner` (the runner).
