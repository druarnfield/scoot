# Can the TCP binding take Kerberos later without a redesign?

Research for [issue #100](https://github.com/druarnfield/scoot/issues/100), a ticket on the map in [issue #96](https://github.com/druarnfield/scoot/issues/96). I only read specifications and source. Nothing here was run against a KDC or an Analysis Services instance. Each claim is marked **verified** (read in a primary source, with the source named) or **inference** (my reasoning from verified facts, not checked against a live server).

## Answer

**Yes, if the XMLA client is built around two seams and nothing below them assumes NTLM.**

1. **A mechanism seam.** A mechanism takes the peer's token and returns the next token to send, and reports when it is done. Nothing else in the client touches a token.
2. **A sealer seam.** Once the mechanism is done, it hands out a sealer. A sealer turns a plaintext chunk into ciphertext of the same length plus a detached token, and does the reverse. It owns its own sequence numbers.

Then the `Authenticate` loop, the sealed-frame header, the BOM frame, chunking and the streaming unsealer stay the same for both mechanisms. Kerberos becomes one new mechanism, one new sealer and a few configuration fields.

Three things differ, and the design must leave room for each:

- **Handshake.** NTLM finishes when the client sends its last token. Kerberos finishes when the client reads the server's last token. Kerberos also needs a KDC, a credential source and realm configuration before the first `Authenticate`.
- **Sealing layout.** NTLM's detached token is a 16-byte signature. Kerberos with AES-SHA1 uses an RFC 4121 Wrap token, and Windows lays it out the way [MS-KILE] 3.4.5.4.1 describes: EC 16, RRC 28, rotated by 44. That makes a 76-byte token in a different internal order from the 60-byte token the fork builds from `gss_wrap_iov`. This finding is new. It probably answers the question the fork left open, and against the fork: its Kerberos path as written is unlikely to work with SSAS (inference).
- **Target name.** Kerberos needs the SPN `MSOLAPSvc.3/<host>`, or `MSOLAPSvc.3/<host>:<instance>` for a named instance, and never a port. NTLM ignores the target. So the connection settings need an instance name or SPN field that is separate from the port.

Pure Go can fill the seams. One library is a real candidate today and one is close:

- `oiweiwei/go-msrpc`'s `ssp` packages already expose the detached form. `Wrap` returns `{Payload: ciphertext, Signature: token}`, and its AES `WrapEx` emits exactly the [MS-KILE] layout. The same interface also has an NTLM mechanism.
- `go-krb5/krb5` gained a sealed RFC 4121 security layer with a `DCEStyle` (MS-KILE) layout on 2026-12-06. The fork's NTLM "split by length delta" trick applies to it unchanged.
- `jcmturner/gokrb5` v8 cannot do it. Its Wrap token is integrity-only.

## NTLM against Kerberos on this binding

| Aspect | NTLM | Kerberos | Status |
|---|---|---|---|
| Spec for the token exchange | [MS-SSAS] 3.2.2: "both the client and server MUST use GSS-API [RFC4178] … exchange … continues back and forth until GSS-API reports completion or error". The tokens travel base64 in `Authenticate/SspiHandshake` and `AuthenticateResponse/return/SspiHandshake` (3.1.4.1.2.1–2) | Same loop, same elements | verified ([MS-SSAS] rev 37.0) |
| Legs | NEGOTIATE →, ← CHALLENGE, AUTHENTICATE →. The client is complete when it emits the third. The server's reply must still be fault-checked (fork `ARCHITECTURE.md` "auth") | AP-REQ →, ← AP-REP (mutual auth, which ADOMD asks for). The client is complete only after it has consumed and verified the AP-REP | NTLM verified live by the fork (D12). Kerberos leg count verified against an MIT KDC by the fork (`test/gss/kerberos/wrap_iov_layout.c`: one client leg without DCE style) |
| Out-of-band needs | None. User, domain and password are enough | A TGT and a service ticket from a KDC (TCP/UDP 88), a credential source (ccache, keytab or password), realm mapping and clock sync | well known; not re-verified here |
| Session key for sealing | Derived from the exchange ([MS-NLMP]) | The acceptor subkey from the AP-REP if present, else the initiator subkey, else the ticket session key. Sequence numbers are seeded from the authenticator and the AP-REP (RFC 4121 §2, §4.2.6) | verified in RFC 4121; `go-krb5` `spnego/security_context.go` implements exactly this order |
| Sealed frame header | `uint16 DATA_SIZE` LE, `uint16 TOKEN_SIZE` LE, DATA, TOKEN | Same | verified: [MS-SSAS] 2.1.3 "Encryption" documents this block, ciphertext first, and says a block may span DIME records. (The fork's notes say [MS-SSAS] does not document the layer. It documents the field order, though not what goes in the token.) |
| Detached token | 16 bytes: version, 8-byte checksum, 4-byte sequence number | AES-SHA1 per [MS-KILE] 3.4.5.4.1: 16 header + rotated {E(filler 16) ‖ E(header copy 16) ‖ HMAC 12} + E(confounder 16) = **76 bytes** (inference from the spec text; arithmetic below). RC4-HMAC uses an RFC 4757 token instead | NTLM verified (fork D4). Kerberos layout verified as spec text; the byte count is inference |
| Ciphertext length | Equals the plaintext (RC4) | Equals the plaintext for AES-CTS and RC4. The frame has no field for an unpadded length, so this must hold | NTLM verified (fork D4). AES verified against MIT (fork D5, zero padding across four enctypes) |
| Mechanism OID on the wire | The fork sends raw NTLMSSP (OID 1.3.6.1.4.1.311.2.2.10), and a live SSAS accepts it | Raw krb5 (1.2.840.113554.1.2.2) or SPNEGO (1.3.6.1.5.5.2). [MS-SSAS] names RFC 4178, which is SPNEGO | raw NTLM verified live (fork D12). Raw krb5 accepted: inference (see below) |
| Target name | Ignored | `MSOLAPSvc.3/<host>` (default instance) or `MSOLAPSvc.3/<host>:<instance>` (named). The port is never in the SPN | verified (Microsoft Learn, "SPN registration for an Analysis Services instance") |

### The handshake loop already fits both

The fork's `auth::Handshake` (`src/xmla/auth.cpp`) loops on "step the context with the last server token, send whatever it produced, stop when it is complete". It handles both completion points:

- For NTLM, it returns after the send. The caller still fault-checks that reply.
- For Kerberos, the second `Step(AP-REP)` returns complete with an empty output, and the loop returns before sending.

A Go port of that loop needs no change for Kerberos. It needs one rule: **a done mechanism may return an empty token, and an empty token is then not an error.**

### The sealing layout, and what the fork's `gss_wrap_iov` gives

**How the fork seals Kerberos (verified, `src/xmla/gss_context.cpp`, `IovSealProvider`).** It calls `gss_wrap_iov` with `HEADER | DATA | PADDING | TRAILER` and takes DATA as the ciphertext. The token is HEADER followed by TRAILER. Against an MIT KDC this gives HEADER 32 = token header 16 + E(confounder) 16 and TRAILER 28 = E(header copy) 16 + HMAC 12, so 60 bytes for AES-SHA1. Padding is 0 (fork research D5). On receive it splits the token with `gss_wrap_iov_length` and refuses any token whose size is not H+T. The fork itself records as **unverified** whether SSAS uses this concatenation or an RFC 4121 rotation.

**What Windows does (verified, [MS-KILE] 3.4.5.4.1, "Kerberos Binding of GSS_WrapEx()").** For AES128/256-CTS-HMAC-SHA1-96:

> For AES-SHA1 ciphers using GSS_WrapEx, the extra count (EC) must not be zero. The sender should set extra count (EC) to 1 block - 16 bytes. … The RRC field … is 12 if no encryption is requested or 28 if encryption is requested. … The trailing meta-data H1 is rotated by RRC+EC bytes, which is different from RRC alone. Thus, the token buffer contains the header … with the rotated H1 that is placed before the encrypted confounder and after the header.

Before rotation, RFC 4121 §4.2.4 gives the encrypted body as `E(confounder ‖ plaintext ‖ filler ‖ header-copy) ‖ HMAC`. Rotating right by EC+RRC = 44 moves `E(filler) ‖ E(header-copy) ‖ HMAC` in front. The Windows token buffer is therefore:

    header(16, EC=16, RRC=28) | E(filler)(16) | E(header copy)(16) | HMAC(12) | E(confounder)(16)     = 76 bytes
    data buffer:              E(plaintext)                                                           = plaintext length

The fork sends:

    header(16, EC=0, RRC=0)   | E(confounder)(16) | E(header copy)(16) | HMAC(12)                      = 60 bytes

The byte counts and orders are **inference**, but each step comes straight from [MS-KILE] and RFC 4121. Four points follow from them:

1. **Is SSAS's seal "GSS_WrapEx"?** The fork's D3 recovered that ADOMD seals with a `SECBUFFER_TOKEN` + `SECBUFFER_DATA` pair. A multi-buffer `EncryptMessage` is what [MS-KILE] models as GSS_WrapEx. So the [MS-KILE] layout is the one SSAS most likely sends and expects (inference). Microsoft's "SSPI/Kerberos Interoperability with GSSAPI" page separately confirms that `EncryptMessage` is the SSPI counterpart of `GSS_Wrap`, sized by `cbSecurityTrailer` (verified).
2. **The fork's Kerberos receive path would likely refuse every SSAS response.** A 76-byte token is not the 60 that `gss_wrap_iov_length` predicts, so it raises "the peer's token layout differs from ours" (inference). Its send path is also likely rejected. A receiver that applies RRC+EC rotation, as [MS-KILE] says Windows does, would misplace the confounder. `go-krb5` documents the same fact: "tokens from a peer that is not using the DCE style are misread by a session that is, and the other way round" (`gssapi/security_layer.go`, `DCEStyle`).
3. **MIT's switch for this layout is tied to the handshake.** The fork rejected `GSS_C_DCE_STYLE` because it adds a handshake leg (D5). Its measurement there, trailer 28 → 44, is EC 16 + 28, which is the [MS-KILE] shape. Under MIT the right wrap layout and the DCE three-leg handshake come together. A pure-Go wrap has no such coupling: it can emit the [MS-KILE] layout after an ordinary two-leg handshake. **This favours a pure-Go client over the fork for Kerberos.**
4. **The Go sealer can treat both mechanisms the same way.** It wraps to one contiguous `token ‖ ciphertext` and splits at `len(wrapped) - len(plain)`. That is the fork's NTLM `WrapSplitSealProvider` approach. It works for Kerberos too, because in the rotated layout the last `len(plain)` bytes are E(plaintext).
   - Caveat on AES-CTS: ciphertext stealing swaps the last two cipher blocks of the whole encrypted body. Those blocks lie in the filler and header copy, which are ≥ 32 bytes after the plaintext, so the plaintext's bytes keep their offsets. This holds only while EC ≥ 16. It is another reason to use the [MS-KILE] EC (inference).

What is still unverified with no domain-joined SSAS to test: whether SSAS also accepts a non-DCE (EC=0) token, and which Kerberos enctype an AD-joined SSAS negotiates (AES-SHA1 is the modern default; RC4-HMAC may remain on old domains). The sealer must refuse an enctype it has no layout for, as the fork refuses a padding mechanism.

### The service principal name

**Verified** (Microsoft Learn, "SPN registration for an Analysis Services instance"):

- The service class is `MSOLAPSvc.3`.
- The host is an FQDN or a NetBIOS name, and admins are told to register both.
- "Although the port number is part of SPN syntax, you never specify a port number when registering an Analysis Services SPN. The colon … is used by Analysis Services to specify the instance name", as in `MSOLAPSvc.3/AW-SRV02.AdventureWorks.com:AW-FINANCE`.
- SSAS "never auto-registers its SPN".
- "A default instance of Analysis Services listening on non-default port can only accept NTLM connections."

Consequences for the design:

- The fork's D8 claim that ADOMD builds `MSOLAPSvc.3/<host>:<port>` contradicts Microsoft's own registration guidance. Follow the documentation: the suffix is the instance name. This matches the fork's `Credential::Target` instance form.
- The client pins a port and does not use the redirector on 2382 (fork `ARCHITECTURE.md`, "Addressing"). For Kerberos to a named instance it still needs the **instance name**, to build the SPN. Connection settings should therefore carry host, port, and an optional instance name and/or SPN override, apart from each other. NTLM uses none of the last two (inference, a design consequence).
- A pure-Go Kerberos client asks the KDC for the principal `MSOLAPSvc.3/<host>[:<instance>]` as written. The fork's worry about krb5 host canonicalisation of `host:port` (D8) is a GSS-API hostbased-service artefact. A library that takes the SPN string directly does not have it. I did not check how each library's `[domain_realm]` mapping treats a `:instance` suffix. That is worth a test when Kerberos is built.

### Raw mechanism against SPNEGO

- **Verified:** [MS-SSAS] cites RFC 4178 (SPNEGO). The server property `Security\SecurityPackageList` is "a comma-separated list of SSPI packages used by server for client authentication", empty by default. The fork's raw NTLMSSP tokens are accepted by a live SSAS (fork D12).
- **Inference:** SSAS accepts with the Windows Negotiate package, which takes raw NTLM and raw RFC 4121 Kerberos tokens as well as SPNEGO. Microsoft engineers described this "universal receiver" behaviour on the Samba cifs-protocol list in 2008. I did not find it in today's [MS-SPNG] text. Raw krb5 is therefore likely to work, and SPNEGO certainly should.
- **If SPNEGO is used with AES Kerberos,** the `mechListMIC` "has to be processed by the recipient" ([MS-SPNG] Appendix A note 8, verified). The library must do that.
- **Design consequence:** SPNEGO is a mechanism that wraps another mechanism. Through the token-in/token-out seam it adds no new shape. The fork already offers `kerberos | negotiate | ntlm`.

## The seam in a Go client

A sketch. The names are illustrative, not the package's public surface (still unspecified on the map):

```go
// Mechanism establishes a security context by exchanging opaque tokens
// inside the Authenticate loop. It is built with its own credentials and
// target; nothing outside it parses a token.
type Mechanism interface {
	// Step consumes the peer's last token (nil on the first call) and returns
	// the token to send. done reports the context is established; out may then
	// be empty (Kerberos) or not (NTLM: the last token is sent, and its reply
	// must still be fault-checked).
	Step(in []byte) (out []byte, done bool, err error)

	// Sealer is valid only once done. It fails if the context did not grant
	// confidentiality and integrity, as the fork's MakeSealProvider does.
	Sealer() (Sealer, error)
}

// Sealer protects one chunk at a time and owns its sequence numbers.
type Sealer interface {
	// Seal returns ciphertext of exactly len(plain) bytes and a detached token.
	// It fails rather than pad, since the frame has no unpadded-length field.
	Seal(plain []byte) (ciphertext, token []byte, err error)
	Unseal(ciphertext, token []byte) (plain []byte, err error)
	// MaxChunk is the largest plaintext per frame. At most 65535, since
	// DATA_SIZE is a uint16 and counts ciphertext, which equals plaintext.
	MaxChunk() int
}
```

What keeps Kerberos an addition:

- **The frame layer never knows a token size.** It reads `TOKEN_SIZE` from the header and passes the bytes through. No constant 16 anywhere (the fork's FR-017 already forbids it).
- **The order of the token inside the frame is the frame layer's business.** Ciphertext comes first on the wire. Each mechanism's internal order (NTLM's `token ‖ ciphertext` from `gss_wrap`, Kerberos's rotated token) stays inside its sealer.
- **The chunk size comes from the sealer.** The fork's 2888 fallback is NTLM's reference chunk size.
- **Credentials are a constructor argument of the mechanism, not a struct with NTLM fields.** NTLM wants domain, user and password. Kerberos wants a ccache, a keytab, or a principal and password, plus a `krb5.conf`. This bears on the map's "Credentials" open item and ADR 0006.
- **Connection settings carry the target fields** (instance name, SPN override) even though NTLM ignores them. Then declaring an SSAS source (#104) does not change shape when Kerberos arrives.
- **Errors keep the fork's privacy rule.** No token and no GSS or krb5 status text goes into an error message, because both carry principal and realm. Wire captures for Kerberos fixtures must be synthesised, as the fork's are.

## Pure-Go Kerberos libraries

All read at HEAD of a shallow clone on 2026-12-19. None of the three below contains cgo (`grep 'import "C"'` finds nothing).

### `jcmturner/gokrb5` v8, Apache-2.0: cannot seal

- HEAD `855dbc7`, last commit 2023-05-06, last push 2024-07-29, 785 stars.
- `v8/gssapi/wrapToken.go` is integrity-only. `NewInitiatorWrapToken` sets `Flags: 0x00`, so the Sealed bit is never set. `SetCheckSum` computes an HMAC over the clear payload. `Unmarshal` treats the bytes between the header and the checksum as plaintext and never decrypts. RRC is carried as a field but never applied.
- Its `crypto` package has the per-etype `EncryptMessage`/`DecryptMessage` (RFC 3962, RFC 8009). You could write an RFC 4121 sealed wrap of about 150 lines on top of it, but the library offers none.
- **Verdict:** not on its own. It is effectively unmaintained, and two maintained forks exist.

### `go-krb5/krb5`, Apache-2.0: a maintained fork of gokrb5, with sealing since 2026-12-06

- HEAD `94d81ea` (2026-12-18), 23 stars, one tag `v0.1.0`, no GitHub releases.
- `gssapi.SecurityLayerSession` with `SecurityLayerConfidentiality` builds sealed RFC 4121 Wrap tokens (`wrapSealed`), and its `Unwrap` decrypts, honouring any RRC.
- Options:
  - `RotateTrailer()`: the MIT non-DCE `gss_wrap_iov` rotated layout.
  - `DCEStyle()`: the doc comment cites [MS-KILE] 3.4.5.4.1, "EC of one cipher block, an RRC field of 28 and a rotation of RRC plus EC". The code sets EC to one cipher block when it would be 0 and computes `rotation = ec + 16 + cksum`, `rrc = rotation - ec`.
  - `AcceptorSubkey()`.
  - These arrived in commit `b2432a2`, "feat(gssapi): add acceptor subkey, trailer rotation and dce style session options (#222)", on 2026-12-06. Sealed-token handling was fixed in `2cde3a4` the same day.
- `spnego.SPNEGO.VerifyMutual` decrypts the AP-REP and keeps the acceptor subkey and sequence number. `SPNEGO.NewSecurityLayerSession` then picks the key in RFC 4121 order and seeds both sequence numbers.
- **Fit:** `Wrap` returns one contiguous token. With `DCEStyle` its tail is E(plaintext), so the sealer splits at `len(token) - len(plain)`, the fork's NTLM technique.
- **Limits:**
  - Rotation is AES-only (RFC 3962, RFC 8009). RC4-HMAC is off by default and must be opted in with `crypto.RegisterDeprecatedRC4HMAC()`. Even then the session refuses rotation for it, and I found no RFC 4757 wrap.
  - The initiator API is SPNEGO-shaped: `InitSecContext` returns a `NegTokenInit`, and `VerifyMutual` expects a `NegTokenResp`. A raw-krb5 mechanism would build `KRB5Token` itself (`NewKRB5TokenAPREQ` is exported) and would have to reproduce the key and sequence selection.
  - The sealing code is two weeks old.

### `oiweiwei/go-msrpc` `ssp/...`, MIT: has the detached form natively

- v1.6.7 (2026-11-19), pushed 2026-12-17, 180 stars. Depends on `jcmturner/gokrb5/v8` and `oiweiwei/gokrb5.fork/v9`.
- `ssp/gssapi.Mechanism` has `Init`, `Wrap`, `Unwrap`, `WrapEx`, `UnwrapEx` and `WrapSizeLimit`. `MessageToken{Payload, Signature}` carries the ciphertext and the detached token separately, which is exactly the frame's two pieces.
- `ssp/krb5/crypto/aes_cts_hmac_sha1.go` has two wrap modes:
  - **`WrapEx`:** EC = 16, header RRC = 28, rotation `ec+RRC` = 44, and the signature is `hdr ‖ E(filler) ‖ E(hdr) ‖ HMAC ‖ E(confounder)`. That is the [MS-KILE] layout byte for byte. `Rotate(iH.Sum(b), ec+RRC)`, then `copy(sgn, b)`, then the rest is written back into the caller's payload in place.
  - **`Wrap`:** EC is computed from the message block size. That is 1 for AES-CTS (`GetMessageBlockByteSize` returns 1 in gokrb5), so EC = 0 for a non-empty payload, rotation 28.
- It also has RC4-HMAC (RFC 4757) and DES ciphers. It has no RFC 8009. Its README says Windows does not support RFC 8009; I did not verify that claim.
- `ssp/krb5` emits a GSS-framed raw krb5 AP-REQ outside DCE style, and handles the AP-REP. `ssp/spnego` and `ssp/ntlm` implement the same `Mechanism` interface, and `ssp/ntlm` has `Wrap`/`WrapEx`. **One dependency could serve NTLM now and Kerberos later through one interface.** That is relevant to #98.
- **Limits:**
  - The API is driven by `context.Context`, with package-level credential and mechanism stores (`gssapi.AddCredential`, `MechanismStore`). It is awkward inside a library that should be lifted out cleanly.
  - The module is large (all of DCE/RPC), though Go compiles only the packages imported.
  - It is built and tested for MS-RPC and SMB, not SSAS.

### Excluded

- `golang-auth/go-gssapi` v3 is an interface only. Its README says the only provider "wraps the C bindings", and that a native Go provider "will come at a later stage". cgo, so excluded.
- I did not survey others, such as WinRM clients that carry their own Kerberos message encryption.

### Recommendation for the seam, not the dependency

Fix the two interfaces above in the NTLM build. When Kerberos is scheduled:

- either adapt `go-msrpc`'s krb5 `WrapEx` (detached already, [MS-KILE] layout),
- or wrap `go-krb5`'s `SecurityLayerSession` with `DCEStyle()` and split by length.

Prove either one by a round trip against an MIT acceptor, as the fork's `test/gss/kerberos` does, and then against a domain-joined SSAS. Choosing between them now would be premature. Both are young in the relevant code, and the deciding facts (enctype negotiated by the target AD, raw krb5 against SPNEGO) need a domain.

## Verified and inference, in one place

**Verified (primary source read):**
- [MS-SSAS] 2.1.3 frame fields and order.
- [MS-SSAS] 3.2.2 GSS-API/RFC 4178 exchange.
- [MS-SSAS] 3.1.4.1 `Authenticate` element shapes.
- [MS-KILE] 3.4.5.4.1 AES-SHA1 EC/RRC/rotation.
- RFC 4121 §4.2.2 flags, §4.2.4 encrypted-body composition and §4.2.5 RRC (receivers must accept any rotation).
- The SSAS SPN format and the "no port" rule (Microsoft Learn).
- [MS-SPNG] note 8 on `mechListMIC` with AES.
- The fork's `IovSealProvider`/`WrapSplitSealProvider`/`Handshake` code and its D4/D5/D8 records.
- The library behaviours quoted above, read in source.

**Inference (not run against SSAS or AD):**
- That SSAS's Kerberos seal is the [MS-KILE] GSS_WrapEx layout (76-byte token for AES-SHA1).
- That the fork's 60-byte layout would therefore fail.
- That SSAS accepts raw krb5 as well as SPNEGO.
- That splitting a DCE-style token by length gives the ciphertext bytes at their plaintext offsets.
- That go-msrpc's or go-krb5's wrap interoperates with Windows. Both claim it in comments and tests against fixtures; I ran neither.

## Sources

- `druarnfield/xmla-extension`, branch `claude/chunked-execute`: `ARCHITECTURE.md`; `src/include/xmla/seal_provider.hpp`, `sealing.hpp`, `gss_context.hpp`, `auth.hpp`; `src/xmla/sealing.cpp`, `gss_context.cpp`, `auth.cpp`; `specs/001-xmla-tcp-binding/research.md` D3–D8; `test/gss/README.md`; `test/gss/kerberos/wrap_iov_layout.c`, `run.sh`; `.github/workflows/kerberos.yml`.
- [MS-SSAS] protocol revision 37.0 (2026-05-25), DOCX from <https://learn.microsoft.com/en-us/openspecs/sql_server_protocols/ms-ssas/>: sections 2.1.3 Encryption, 3.1.4.1 Authenticate, 3.2.2 Authentication and Encryption, 3.2.4 Generating and Parsing Messages, product behavior note 395, server property `Security\SecurityPackageList`.
- [MS-KILE] 3.4.5.4.1 Kerberos Binding of GSS_WrapEx(): <https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-kile/e94b3acd-8415-4d0d-9786-749d0c39d550>
- [MS-SPNG] Appendix A: <https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-spng/211417c4-11ef-46c0-a8fb-f178a51c2088>
- RFC 4121: <https://www.rfc-editor.org/rfc/rfc4121>
- SPN registration for an Analysis Services instance: <https://learn.microsoft.com/en-us/analysis-services/instances/spn-registration-for-an-analysis-services-instance>
- SSPI/Kerberos Interoperability with GSSAPI: <https://learn.microsoft.com/en-us/windows/win32/secauthn/sspi-kerberos-interoperability-with-gssapi>
- Raw tokens accepted by Windows SPNEGO ("universal receiver"), secondary and historical: <https://lists.samba.org/archive/cifs-protocol/2008-August/000284.html>
- `jcmturner/gokrb5` @ `855dbc7`: `v8/gssapi/wrapToken.go`, `v8/crypto/`, `v8/messages/APRep.go`.
- `go-krb5/krb5` @ `94d81ea`: `gssapi/security_layer.go`, `gssapi/wrap_token.go`, `spnego/security_context.go`, `spnego/accept_reply.go`, `spnego/spnego.go`, `BREAKING.md`.
- `oiweiwei/go-msrpc` @ `f43dacb` (v1.6.7 line): `ssp/gssapi/{gssapi,mechanism,context}.go`, `ssp/krb5/{gssapi,authentifier}.go`, `ssp/krb5/crypto/{crypto,aes_cts_hmac_sha1}.go`, `ssp/krb5/README.md`, `ssp/ntlm/gssapi.go`.
- `golang-auth/go-gssapi` @ `2608ef5`: `README.md`.
