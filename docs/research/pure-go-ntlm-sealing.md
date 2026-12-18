# Pure-Go NTLM login and message sealing for SSAS

Research for issue #98 (map #96). Researched 2026-12-19.

**Question.** SSAS's TCP binding carries NTLM tokens in a SOAP `Authenticate` loop and then seals every message as `uint16 dataSize | uint16 tokenSize | ciphertext | token`. The fork does this with `gss-ntlmssp`. Which maintained pure-Go libraries implement NTLMv2 session security (sign and seal, [MS-NLMP] 3.4), not only authentication? What are their licences, and can their output be laid out as the frame wants? If none fits, how much would scoot write itself?

**How claims are labelled.**

- **[source]** read in the source code at the commit given.
- **[spec]** stated in [MS-NLMP] on learn.microsoft.com.
- **[tested]** observed by running the programs in [`pure-go-ntlm-sealing-probe/`](pure-go-ntlm-sealing-probe/) on the dev machine (Go 1.27.5, `CGO_ENABLED=0`; Docker 29.10.2; Ubuntu 24.04 `gss-ntlmssp` 1.2.0-1build3).
- **[inferred]** follows from the above but was not observed directly.

Nothing here was run against SSAS. The acceptor in every test is `gss-ntlmssp`, the same library the fork uses, acting as the server. Whether SSAS (Windows SSPI) accepts the same bytes is the job of the prototype (#102).

---

## 1. Answer

1. **Yes. Two pure-Go routes work today, and both were tested against `gss-ntlmssp` in the exact SSAS frame layout, in both directions, from 1 byte to 65,519 bytes per frame.** [tested]
   - **`github.com/oiweiwei/go-msrpc/ssp/ntlm`** (MIT) is a complete NTLMv2 initiator with GSS-style `Wrap`/`Unwrap` that already returns the ciphertext and the 16-byte signature as **separate** fields. That is the frame's two halves with no splitting.
   - **`github.com/Azure/go-ntlmssp`** (MIT, Microsoft) does the handshake and, on its unreleased `main`, hands back the exported session key. Sealing on top of that is **41 non-blank lines** of Go (key derivation, RC4, HMAC-MD5, sequence numbers). `masterzen/winrm` took this route in 2026.
2. **Recommendation: Azure/go-ntlmssp for the handshake, plus scoot's own ~40-line seal.** It has no dependencies, Microsoft maintains it, and it keeps the XMLA client package easy to lift into its own module. The seal is small and pinned by the [MS-NLMP] test vector. Keep go-msrpc as the fallback if the Azure handshake fails against SSAS, and as a test oracle. The trade-offs are in section 5.
3. **The layout question has an exact answer.** `gss-ntlmssp`'s `gss_wrap` output is `signature(16) || RC4 ciphertext(len(plaintext))`, with no padding and no rotation. So the fork's "split at `wrapped_len - plain_len`" always splits at 16. A Go seal that returns `(ciphertext, signature)` writes the frame directly as `dataSize = len(ciphertext)`, `tokenSize = 16`, ciphertext, then signature. [source] [tested]
4. **One trap to design against.** go-msrpc's `Wrap` sends the plaintext **unencrypted**, with a valid signature, if the message token does not carry `Confidentiality`. It does not return an error. The first test run hit exactly this (section 3.2). Whichever route scoot takes, the seal must fail if confidentiality is not in force, as the fork's `conf_state` check does.

---

## 2. What `gss_wrap` under `gss-ntlmssp` produces, and how it maps to the frame

### 2.1 The token layout [source]

`gss-ntlmssp` at `3fd160dba510`, `src/gss_signseal.c`, `gssntlm_wrap`:

- The output buffer is `input_length + NTLM_SIGNATURE_SIZE` long. `signature.data` points at offset 0 and `output.data` at offset 16. So the layout is **signature first, then ciphertext**, and the ciphertext is exactly as long as the plaintext.
- `conf_req_flag == 0` is ignored ("always seal").
- `gssntlm_wrap_size_limit` returns `req_output_size - 16`. The overhead is always 16.
- `gssntlm_unwrap` reads the first 16 bytes as the signature and decrypts the rest.

The fork's own probe (`test/gss/ntlm/wrap_split.c` on `claude/chunked-execute` at `cdef5907bf7f`) measured an overhead of 16 at every size it tried. It also confirmed that `gss_wrap_iov` is unavailable under `gss-ntlmssp`.

### 2.2 What goes into the 16 bytes [spec] [source]

With extended session security (ESS) and key exchange negotiated, which is the case here (section 4), the signature is `NTLMSSP_MESSAGE_SIGNATURE` ([MS-NLMP] 2.2.2.9.1 and 3.4.4.2, ["With Extended Session Security"](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-nlmp/a92716d5-d164-4960-9e15-300f4eef44a8)):

| bytes | field | value |
|---|---|---|
| 0–3 | Version | `01 00 00 00` |
| 4–11 | Checksum | `RC4(Handle, HMAC_MD5(SigningKey, SeqNum ‖ plaintext)[0..7])` |
| 12–15 | SeqNum | the sequence number, little-endian, in clear |

`SEAL` ([MS-NLMP] 3.4.3, ["Message Confidentiality"](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-nlmp/115f9c7d-bc30-4262-ae96-254555c14ea6)) is `Sealed = RC4(Handle, Message)` followed by `Signature = MAC(Handle, SigningKey, SeqNum, Message)`. The **same RC4 handle** encrypts the message and then the 8-byte checksum, in that order, and the MAC is taken over the **plaintext**. `gss-ntlmssp`'s `ntlm_seal` in `src/ntlm_crypto.c` does exactly this: `RC4_UPDATE` the message, then `ntlmv2_sign` with the same `seal_handle`, then `seq_num++`. [source]

### 2.3 Mapping to the SSAS frame

```
gss_wrap output :  [ signature 16 ][ ciphertext n ]
SSAS frame      :  [ n : u16 LE ][ 16 : u16 LE ][ ciphertext n ][ signature 16 ]
```

On receive, rejoin as `signature ‖ ciphertext` for `gss_unwrap`, or hand the two halves straight to a detached-signature API. [MS-NLMP] itself models this as detached: `GSS_WrapEx` (3.4.6, ["GSS_WrapEx() Call"](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-nlmp/a06bfc2b-30fc-4483-b876-a9386f4808ed)) returns the encrypted buffers and a separate `signature` output. That is SSPI's `SECBUFFER_DATA`/`SECBUFFER_TOKEN` pair, which the fork's ARCHITECTURE.md says ADOMD uses. [spec]

### 2.4 State that must carry across messages [spec]

- **Connection-oriented mode:** "the client and server sealing keys are computed only once per session" ([MS-NLMP] 3.4, ["Session Security Details"](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-nlmp/d1c86e81-eb66-47fd-8a6f-970050121347)). There is one RC4 keystream per direction, never reset, so frames must be sealed and unsealed strictly in order. That includes the separate BOM frame the fork seals before each body.
- There is one sequence number per direction, starting at 0, incremented once per sealed message.
- **Datagram mode** rekeys per message. It is not used here: neither the fork nor either Go route sets `NTLMSSP_NEGOTIATE_DATAGRAM`. [tested, from the flags in section 4]

---

## 3. Survey of pure-Go libraries

| library | sign/seal? | usable how | licence | maintenance (last code change) | output is detached? |
|---|---|---|---|---|---|
| **oiweiwei/go-msrpc** `ssp/ntlm` | yes, full GSS Wrap/Unwrap/WrapEx | exported, importable | MIT | active; v1.6.7 2026-11-19, commits 2026-12; 1 main author (234 commits) | **yes**: `MessageToken{Payload, Signature}` |
| **Azure/go-ntlmssp** | handshake only; exports the session key on `main` | exported, importable; seal written by the caller | MIT | Microsoft; key export 2026-08-24 and MIC 2026-11-11 are **untagged** (latest tag v0.1.1, 2026-04-23) | n/a: the caller writes the seal |
| masterzen/winrm | its own seal on top of Azure | unexported (`ntlm_sealing.go`, 122 lines) | Apache-2.0 | active (2026-12) | yes, `(ciphertext, signature)` |
| bodgit/ntlmssp | yes, `SecuritySession.Wrap(b) (msg, sig, err)` | exported | BSD-3-Clause | stale: last code 2023-10, dependabot to 2024-05, no releases; winrm migrated off it | yes |
| hirochachacha/go-smb2 | `Seal`/`Unseal` exist | `internal/ntlm`, not importable; public `auth.Initiator` exposes only `GetMIC`/`VerifyMIC`; client never requests `NEGOTIATE_SEAL` | BSD-2-Clause | active (2026-10) | no: `signature ‖ ciphertext`, same as `gss_wrap` |
| jfjallid/go-smb `ntlmssp` | yes, `Seal`, `EncryptAndSign` | exported; heavy pentest-toolkit module (forked gokrb5, ldap, ndr) | MIT | 2026-08 | `EncryptAndSign` yes |
| TheManticoreProject/Manticore `crypto/spnego/ntlm/security` | yes, `SealWith` | exported; large offensive-tooling monorepo with its own RC4 | MIT | active (2026-12) | yes |
| m7913d/go-ntlm (Thomson Reuters lineage) | yes, `V2Session.Seal` | exported | BSD-style (Thomson Reuters 2013) | 2024-05, 4 stars; original repo gone | yes |
| LeakIX/ntlmssp | yes (bodgit fork) | exported | BSD-3-Clause | dead (2022) | yes |

All the "yes" entries above were confirmed by reading the seal function at these commits: go-msrpc `f43dacbf257d`, Azure `ab9b51f58750`, winrm `da935e8e1142`, bodgit `31973bb52d9b`, go-smb2 `7f69f6587832`, go-smb `f002be42e8ec`, Manticore `9b6fdf9c5fe4`, m7913d `1aa95dc36118`. Maintenance is from `git log` and the GitHub API. [source]

Only the first two are credible dependencies for scoot. The rest are internal, stale, or part of large offensive-security toolkits.

### 3.1 go-msrpc in detail [source]

- `ssp/ntlm/gssapi.go`, `Mechanism.Wrap`: checksum over the plaintext, then `ApplyOutboundCipher` (RC4 the payload in place), then `MakeOutboundSignature` (RC4 the checksum with the same handle, then sequence number++). It returns `MessageToken{Payload: ciphertext, Signature: 16 bytes}`. `Unwrap` takes them separately, or splits `Payload[:16]` off if `Signature` is empty. The order matches [MS-NLMP] 3.4.3 and `gss-ntlmssp`.
- Key derivation (`authentifier.go`, `makeSignKey`/`makeSealKey`) follows SIGNKEY/SEALKEY ([MS-NLMP] 3.4.5.2/3.4.5.3), including the 128/56/40-bit truncation.
- `Config.Negotiate()` requests SIGN, KEY_EXCH, ESS and 128 always, and SEAL (with LM_KEY) when confidentiality is asked for. `NewConfig()` requests a MIC. NTLMv2 is the default.
- **API shape.** State lives in a `context.Context` built by `gssapi.NewSecurityContext(...)`, and every call goes through `gssapi.InitSecurityContext`/`Wrap`/`Unwrap` on that context. `Mechanism.New` refuses `MutualAuthn` with `ErrMutualAuthnNotSupported`, so scoot must not ask for it. The fork asks for `GSS_C_MUTUAL_FLAG`, but `gss-ntlmssp` ignores it, so leaving it out changes nothing on the wire [inferred from `gss_sec_ctx.c`, which maps only INTEG/REPLAY/SEQUENCE/CONF/ANON/IDENTIFY/DATAGRAM to NTLM flags].
- **Weight.** `go list -deps ./ssp/ntlm` is 200 packages, including two copies of gokrb5 (`jcmturner/gokrb5/v8` and `oiweiwei/gokrb5.fork/v9`), pulled in by `ssp/credential`. It builds with `CGO_ENABLED=0`. [tested]
- go-msrpc has no unit test of seal against the [MS-NLMP] vector, so I ran one (section 3.3).

### 3.2 The silent-plaintext trap [tested]

The first interop run passed `MessageToken{Payload: plain}` to `gssapi.Wrap` with no `Capabilities`. `gssapi.Wrap` fills them from the context's default options, and there were none, so `Mechanism.Wrap` skipped `ApplyOutboundCipher`. It returned the plaintext with a valid 16-byte signature and no error. `gss-ntlmssp` then tried to decrypt plaintext and failed with `GSS_S_BAD_SIG`. Setting `Capabilities: gssapi.Confidentiality | gssapi.Integrity` on each `Wrap`/`Unwrap` (or as a default option) fixed it. Against a server that did not check, this would put a query in clear on the wire. A scoot seal layer must check that the returned token still has `Confidentiality` set and refuse otherwise, the same rule as the fork's `conf_state` check.

### 3.3 Known-answer test [spec] [tested]

[MS-NLMP] 4.2.4.4 (NTLMv2 GSS_WrapEx example; the values are reproduced in go-smb2's and bodgit's tests): random session key `55`×16, plaintext `"Plaintext"` in UTF-16LE, sequence number 0, ESS + KEY_EXCH + 128.

| | expected | go-msrpc exported primitives |
|---|---|---|
| client signing key | `4788dc861b4782f35d43fd98fe1a2d39` | match |
| client sealing key | `59f600973cc4960a25480a7c196e4c58` | match |
| sealed data | `54e50165bf1936dc996020c1811b0f06fb5f` | match |
| signature | `01000000 7fb38ec5c55d4976 00000000` | match |

Program: [`pure-go-ntlm-sealing-probe/vector/`](pure-go-ntlm-sealing-probe/vector/main.go). It calls `ssp/crypto.MD5`, `ntlm.NewCipher`, `Cipher.Checksum` and `Cipher.XORKeyStream` in the order `Mechanism.Wrap` uses them.

---

## 4. Interop against `gss-ntlmssp` in the SSAS frame [tested]

[`acceptor.c`](pure-go-ntlm-sealing-probe/acceptor.c) is a `gss-ntlmssp` acceptor in an Ubuntu 24.04 container ([`Dockerfile`](pure-go-ntlm-sealing-probe/Dockerfile); test user `TESTDOM\probeuser` in `NTLM_USER_FILE`). It reads length-prefixed tokens on stdin. Each sealed message arrives as an SSAS frame (`u16 dataSize | u16 tokenSize | ciphertext | token`). The acceptor rejoins it token-first, calls `gss_unwrap`, checks the plaintext, then `gss_wrap`s a different reply of the same length and sends it back as an SSAS frame. Each Go client runs it with `docker run -i` as a subprocess:

| client | handshake | seal | frames (bytes of plaintext) | result |
|---|---|---|---|---|
| [`gomsrpc/`](pure-go-ntlm-sealing-probe/gomsrpc/main.go) | go-msrpc v1.6.7 | go-msrpc `gssapi.Wrap`/`Unwrap` | 3, 1, 60, 563, 2888, 4096, 65519 | all unwrap on both sides; token 16 each way |
| [`azure/`](pure-go-ntlm-sealing-probe/azure/main.go) | Azure/go-ntlmssp `v0.1.2-0.20261111092545-5846b35b583b` | 41 lines in the file | same | all unwrap on both sides; token 16 each way |

The sizes include 3 (the BOM frame), 2888 (the fork's fallback chunk) and 65519 (the largest plaintext a u16 frame can hold after the 16-byte token is subtracted, per `gss_wrap_size_limit(65535)`). The run of seven frames per connection exercises RC4 keystream and sequence-number continuity in both directions.

NEGOTIATE flags on the wire (decoded from the captured messages; [`initflags.c`](pure-go-ntlm-sealing-probe/initflags.c) captures the fork's):

| initiator | NEGOTIATE flags | notes |
|---|---|---|
| fork (`gss-ntlmssp` 1.2.0, fork's req flags) | `0xe2088237` | UNICODE, OEM, REQUEST_TARGET, SIGN, SEAL, NTLM, ALWAYS_SIGN, ESS, VERSION, 128, KEY_EXCH, 56 |
| go-msrpc | `0xe00892b5` | as the fork, minus OEM and VERSION, plus LM_KEY and OEM_DOMAIN_SUPPLIED |
| Azure (`RequestSealing`) | `NTLM, UNICODE, SIGN, SEAL, ALWAYS_SIGN, ESS, TARGET_INFO, 128, KEY_EXCH, 56` (from `negotiate_message.go`) | no REQUEST_TARGET, no VERSION |

All three negotiate the same **session-security** set: SIGN, SEAL, ESS, KEY_EXCH, 128. After the challenge, the agreed flags were `0xe28a9235` (go-msrpc) and `0xe20a8231` (Azure), and both include those five. So the seal algorithm and key sizes are the same across all three [tested]. Whether SSAS cares about the other differences (VERSION, OEM, LM_KEY, REQUEST_TARGET, MIC) is unknown until #102 runs. [inferred]

---

## 5. What scoot would own on each route

### Route A: import go-msrpc `ssp/ntlm`

- Scoot writes: the frame (8 lines), building the context, and the confidentiality check from section 3.2.
- Costs: 200 transitive packages, including two gokrb5 copies, in a package meant to be lifted into its own module. The context-as-mutable-state API. One main maintainer.
- Gains: a complete, tested NTLMv2 initiator (MIC, target info, channel bindings) and a Kerberos mechanism behind the same `gssapi.Wrap` interface. Its `krb5` `Mechanism.Wrap` also returns `{Payload, Signature}` [source, `ssp/krb5/gssapi.go`]. Whether that matches what SSAS wants for Kerberos was not checked.

### Route B (recommended): Azure/go-ntlmssp handshake + scoot's own seal

- Azure provides NEGOTIATE (`NewNegotiateMessageWithOptions{RequestSealing: true}`) and AUTHENTICATE (`NewAuthenticateMessage(..., &AuthenticateMessageOptions{ExportedSessionKey: &key, RequireSealing: true, NegotiateMessage: neg})`), with NTLMv2, KEY_EXCH and MIC. `RequireSealing` makes it fail if the server's CHALLENGE drops SIGN, SEAL, KEY_EXCH or 128. It has zero module dependencies. [source]
- Scoot writes ([MS-NLMP] 3.4.3–3.4.5, ESS only, connection-oriented):
  - SIGNKEY and SEALKEY: `MD5(key ‖ magic constant ‖ 0x00)`, four constants. 128-bit only: refuse anything else, which `RequireSealing` already guarantees.
  - Two RC4 handles (`crypto/rc4`), one per direction, initialised once.
  - MAC: `HMAC_MD5(signKey, LE32(seq) ‖ plaintext)[:8]`, RC4'd with the direction's handle **after** the message, then `01000000 ‖ checksum ‖ LE32(seq)`, then seq++.
  - Seal is RC4 the message, then MAC over the plaintext. Unseal is RC4, MAC over the result, then a constant-time compare.
  - That is 41 non-blank lines in the probe. A production version adds error paths, the confidentiality and size checks, and tests against the 4.2.4.4 vector and the `gss-ntlmssp` harness. Expect about 150 lines including tests. [inferred]
- Not needed: NTLMv1, LM_KEY sealing, datagram rekeying, 40/56-bit keys.
- Costs: Azure's key export and MIC are on `main` only, so scoot pins a pseudo-version until a tag ships. The seal is scoot's to keep correct, but it is pinned by a spec vector and is the same code shape `masterzen/winrm` ships against real Windows WinRM [inferred from its tests and transport; not run here].
- Owning the handshake too (instead of Azure) would add NTOWFv2, NTLMv2 response, AV pairs, the message encodings and the MIC. For scale, `bodgit/ntlmssp`'s non-test code is about 1,400 non-blank lines, and that includes NTLMv1 and the HTTP glue. An NTLMv2-only initiator would be several hundred lines [inferred]. There is no reason to do that while Azure exists.

### Why B over A

The map wants the XMLA client to be a package with no scoot imports that can be lifted into its own module. Under route A, every importer of that module would inherit 200 packages and two Kerberos stacks in order to use NTLM. Under route B it inherits one dependency-free Microsoft module and 41 lines of crypto. The crypto is checked against the spec's own test vector and against the library the fork uses. If the Azure handshake turns out to be the part SSAS rejects, switching the handshake to go-msrpc leaves the seal and the frame unchanged, because both routes produce the same detached `(ciphertext, signature)` pair.

---

## 6. Licences

- go-msrpc: MIT. Azure/go-ntlmssp: MIT (Copyright Microsoft Corporation). gss-ntlmssp: ISC. masterzen/winrm: Apache-2.0. bodgit/ntlmssp: BSD-3-Clause. go-smb2: BSD-2-Clause. [source, GitHub licence metadata]
- Importing an MIT module needs only the notice in distributed binaries. Route B's seal is written from [MS-NLMP], not copied from any library, so it carries no third-party notice. #99 should still record this.

---

## 7. Open, for the prototype (#102)

1. Does SSAS accept the Azure NEGOTIATE (no REQUEST_TARGET, no VERSION) and its MIC? If it does not, try go-msrpc's NEGOTIATE, then the fork's exact flag set (`0xe2088237`).
2. Does SSAS's sealing match `gss-ntlmssp`'s for the same negotiated flags? Expected yes, since both implement [MS-NLMP] 3.4 and the fork works. Not verified here.
3. Does SSAS demand any flag the Go initiators do not set?

## 8. Reproducing

```sh
cd docs/research/pure-go-ntlm-sealing-probe
docker build -t r98-acceptor .
(cd vector  && CGO_ENABLED=0 go run .)          # MS-NLMP 4.2.4.4 known-answer test
(cd gomsrpc && CGO_ENABLED=0 go run .)          # go-msrpc <-> gss-ntlmssp
(cd azure   && CGO_ENABLED=0 go run .)          # Azure + own seal <-> gss-ntlmssp
docker build -t r98-flags -f Dockerfile.flags . && docker run --rm r98-flags /initflags   # fork's NEGOTIATE flags
```

The Go programs use `GOFLAGS=-mod=mod` to resolve modules. No `go.sum` is committed.
