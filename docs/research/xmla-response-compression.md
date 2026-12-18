# Is response compression feasible for the pure-Go XMLA client?

Research for [issue #108](https://github.com/druarnfield/scoot/issues/108), a ticket on the map in [issue #96](https://github.com/druarnfield/scoot/issues/96). I read specifications and source, and ran a small Go probe against the test vectors published in [MS-XCA]. **Nothing here was run against an Analysis Services server.** Each claim is marked **verified** (read in a primary source, which is named), **tested** (the probe in [`xmla-response-compression-probe/`](xmla-response-compression-probe/) checks it), **third-party** (what someone else's code or notes report, not checked by me), or **inference** (my reasoning, not checked against a live server).

Sources:

- [MS-SSAS] v37.0, 25 May 2026: sections 2.1, 2.1.1, 2.1.3, 2.1.4, 2.1.5, 3.2.3, 3.2.4, 3.2.5, the section 4.1 examples, and product-behaviour notes <3> and <9>.
- [MS-XCA] v10.0, 23 April 2024: sections 1.3, 2.3, 2.4 and 3.1.
- [MS-BINXML] v9.0, 31 October 2025: sections 1.3, 1.4 and 2.3.
- Microsoft Learn, "Network properties" (Analysis Services server properties) and "Connection string properties (Analysis Services)".
- The fork `druarnfield/xmla-extension@claude/chunked-execute`: `ARCHITECTURE.md`, `src/xmla/dime.cpp`, `src/include/xmla/dime.hpp`, and research D2 in `specs/001-xmla-tcp-binding/research.md`.
- `klauspost/compress` v1.21.0 `xpress/xpress.go`; `jfjallid/go-smb` `smb/compress/lzxpress.go`; `crazy-treyn/pbi_scanner` (MIT) `src/xpress.cpp`, `src/xmla.cpp` and `docs/xmla_transport_performance.md`.

Two repositories that turned up in code search hold decompiled ADOMD.NET sources. I did not open them; ticket #99's provenance rule excludes anything decompiled.

## Answer

**Yes, for compression alone. It is small, fully specified, and separable from binary XML. Recommendation: not in the spec's first cut. Do it as the first follow-up after parity, and have the first cut leave a seam for it. Leave binary XML out (never, unless a measurement says otherwise).**

- **The algorithm is fully specified in [MS-SSAS] itself.** Section 3.2.5 gives the decompression pseudocode, and it is [MS-XCA] plain LZ77, not LZ77+Huffman and not LZNT1. It is the 2.4 decoder minus the 32-bit length escape, and it is driven by the output size, not by an end marker. Section 2.1.4 gives the block framing: `ORIGINAL_SIZE` LE32, `COMPRESSED_SIZE` LE32, then the data (verified).
- **The order is documented.** On TCP the sender builds the SOAP envelope, encodes binary XML if enabled, compresses, seals, then frames into DIME (3.2.4). The receiver reverses it: DIME, unseal, decompress, decode. A compression block may span DIME records and sealed blocks (2.1.4) (verified).
- **Compression is separable from binary XML.** `text/xml`, `application/sx`, `application/xml+xpress` and `application/sx+xpress` are four separate content types (2.1.1). `RESP_SX` and `RESP_XPRESS` are independent bits, and the server picks per bit "based on what the client supports" (3.2.3) (verified). Microsoft documents `Protocol Format` and `Transport Compression` as separate connection-string properties, and `EnableBinaryXML` and `EnableCompression` as separate server settings (verified, Learn). The fork records that setting the response-compression bit gets back compressed XML, not binary XML. A third-party client negotiates `application/xml+xpress` against Power BI (third-party). Nobody here has seen SSAS answer `RESP_XPRESS=1, RESP_SX=0` with `application/xml+xpress` over TCP, but every source points that way (inference).
- **Only decompression is needed.** The client can leave `REQ_XPRESS` clear and send plain-text requests. Microsoft says ADOMD.NET and AMO do exactly that (verified, Learn).
- **Pure Go.** `klauspost/compress/xpress` (BSD-3-Clause, since v1.20.0, August 2026) exports a plain-LZ77 decoder, `AppendDecompressed`. It reproduces the [MS-XCA] vectors (tested). But it ends a block the [MS-XCA] way, on an end marker, and does not parse the [MS-SSAS] framing. Writing the [MS-SSAS] 3.2.5 decoder from scratch took about 80 lines with bounds checks, plus about 25 for the framing. It matches the [MS-XCA] vectors and agrees with klauspost on about 2,500 random streams (tested). **Scoot should write its own, and use klauspost only as a test oracle.**
- **Gain (inference).** Text XML rowsets repeat the same element names in every cell, which is what LZ77 is good at. A third party measured 282 MB of text XML shrinking to about 10 MB with this compression, on Power BI over HTTP. Over a gigabit LAN the Go parser, not the wire, is likely the limit, so the gain is modest. Over a VPN or WAN link of about 100 Mbit/s it could cut a several-GB run by close to an order of magnitude. The Actions runner talks to `localhost`, so it cannot measure this. The Azure VM (#101) can.

## What [MS-SSAS] negotiates

### Content types and the OPTIONS byte (verified, 2.1.1)

The DIME `TYPE` of a message's first record names the content type:

| TYPE_LENGTH | TYPE | Content |
|---|---|---|
| 8 | `text/xml` | clear-text XML |
| 14 | `application/sx` | binary XML [MS-BINXML] |
| 22 | `application/xml+xpress` | compressed XML |
| 21 | `application/sx+xpress` | compressed binary XML |

`OPTIONS` is 4 bytes. Only the first byte is used, and the other three MUST be zero. From the least significant bit: `NEGO`, `REQ_SX`, `REQ_XPRESS`, `RESP_SX`, `RESP_XPRESS`, then three reserved bits that MUST be 0. These match the fork's `0x01, 0x02, 0x04, 0x08, 0x10` in `dime.hpp`.

### The procedure (verified, 3.2.3)

- "The first request sent by the client and the server response are both always text XML."
- The client controls negotiation, and the server keeps no state about it. `NEGO` SHOULD be 0 in the first request and 1 in every later one.
- "The client uses the RESP_SX and RESP_XPRESS flags to inform the server whether it supports responses with binary XML and compression. The server uses the RESP_SX and RESP_XPRESS flags to inform the client whether it will use binary XML and compression in its responses. This decision is based on what the client supports as well as the server capabilities."
- "Because the server does not remember the current state of negotiation, the client and server MUST send these flags in every request and response."
- Every worked example in section 4.1 sends all-zero flags apart from `NEGO`. That is clear text throughout, which is what the fork does.

### What the server does by default (verified, product-behaviour note <3>)

> By default, Analysis Services uses the content type application/sx+xpress. However, it can be configured to use the other content types (text/xml, application/sx, or application/xml+xpress).

The server settings are `Network\Requests\EnableBinaryXML`, `Network\Requests\EnableCompression`, `Network\Responses\EnableBinaryXML`, `Network\Responses\EnableCompression` and `Network\Responses\CompressionLevel` (Learn, "Network properties"). That page does not give their defaults. **So a server may have response compression switched off, and a client that asks for it must still accept `text/xml`.**

On the client side, the connection-string properties are `Protocol Format` (`Default`, `XML`, `Binary`) and `Transport Compression` (`Default`, `None`, `Compressed`, where "Compressed uses XPRESS compression"). Learn says "AMO and ADOMD.NET format the requests as Text, but accept responses in binary or compressed format" (verified).

### Where compression sits relative to the sealed frame (verified, 3.2.4, 2.1.3, 2.1.4)

On TCP, to generate a message:

1. Generate the SOAP envelope.
2. If binary XML is enabled, encode it.
3. If compression is enabled, compress. "The message can be divided into multiple compression data blocks."
4. If encryption is enabled, seal with GSS-API, in one or more encryption data blocks.
5. Compose DIME records.

To parse a message, the steps run in reverse: combine the DIME records, decrypt every encryption block, decompress every compression block, decode binary XML or text XML, then parse the SOAP envelope.

So the stack is **DIME ⟶ sealed frame (2.1.3: `DATA_SIZE` LE16, `TOKEN_SIZE` LE16, data, token) ⟶ compression blocks (2.1.4) ⟶ XML**. 2.1.4 says "a compression data block can span multiple DIME records or encryption data blocks", so the decompressor has to sit on the reassembled, unsealed byte stream and cannot assume block alignment with either layer below. Note too that 2.1.3 and 2.1.4 together document the sealed frame layout, which the fork's notes say [MS-SSAS] does not. Ticket #100 found the same.

The HTTP binding carries the same five flags in `X-Transport-Caps-Negotiation-Flags` (2.1.2). `Content-Encoding: deflate` is separate: it is used only toward Office 365 (note <9>). Neither matters for the TCP binding.

## Which XPRESS

### [MS-SSAS] 3.2.5 is [MS-XCA] plain LZ77 (verified)

[MS-SSAS] 2.1.4 gives the block layout:

| Field | Meaning |
|---|---|
| `ORIGINAL_SIZE` (32 bits, LE) | size of the data before compression |
| `COMPRESSED_SIZE` (32 bits, LE) | size of the data after compression |
| `DATA` | compressed data |

[MS-SSAS] 3.2.5 says "the client or server can choose any compression algorithm as long as the compressed data blocks can be decompressed using the following decompression algorithm", then gives that algorithm in pseudocode. It does not cite [MS-XCA], and [MS-XCA] is not in its reference list. Compared line by line with [MS-XCA] 2.4 (plain LZ77 decompression), it reads 32-bit flag words tested from bit 31 down. A clear flag is a literal byte. A set flag is an LE16 match word with offset−1 in the top 13 bits, so the window is 8 KiB, and length−3 in the low 3 bits. A length of 7 escapes to the shared-nibble scheme, then 15 escapes to a byte, then 255 escapes to an LE16 that has 22 subtracted. It is not LZ77+Huffman ([MS-XCA] 2.1/2.2, the WIM and Compact OS format) and not LZNT1 (2.5).

It differs from [MS-XCA] 2.4 in three ways:

| | [MS-XCA] 2.4 | [MS-SSAS] 3.2.5 |
|---|---|---|
| End of a block | a set flag with no input left ("Decompression is complete"); the 2.3 encoder pads the last flag word with ones | the loop runs `WHILE OutputBufferIndex < OutputBufferSize`, so it ends on `ORIGINAL_SIZE` and never reads the padding |
| LE16 length of 0 | escapes to an LE32 length | not handled (it would underflow; a decoder should treat it as corrupt) |
| Errors | MUST fail on any out-of-bounds read or write | no bounds checks at all |

Each block decompresses into a fresh output buffer, and match offsets reach back only into that block's output. **Blocks are independent**, so the decompressor can stream block by block in bounded memory (verified from the pseudocode's buffer handling).

### What [MS-SSAS] leaves unsaid

These need a capture from a real server before code depends on them:

1. **Block size.** Nothing caps `ORIGINAL_SIZE`. pbi_scanner rejects blocks over 65,535 bytes and has worked against Power BI, so Microsoft's encoder probably emits blocks of 64 KiB or less (third-party). A Go client should still cap the size, so that a corrupt header cannot force a 4 GiB allocation.
2. **Stored blocks.** pbi_scanner copies a block verbatim when `ORIGINAL_SIZE == COMPRESSED_SIZE` (third-party). [MS-SSAS] does not say this. Read strictly, such a block would go through the LZ77 decoder and fail. The probe's `TestFrames` shows the strict reading rejecting a stored block (tested, synthetic data). This is the most likely trap.
3. **Flag padding.** [MS-SSAS] does not require the encoder to pad the last flag word with ones, so a decoder that stops on the [MS-XCA] end marker could reject a stream that [MS-SSAS] accepts. `TestTerminationDiffers` shows this on a synthetic stream (tested). Whether SSAS ever pads with zeros is unknown. A decoder driven by `ORIGINAL_SIZE`, as [MS-SSAS] specifies, avoids the question.
4. **When compression starts.** The first exchange is always text. The spec does not say whether a later `AuthenticateResponse`, which is still unsealed, can come back compressed. The safe design keys the decode stage on each message's DIME `TYPE`, not on connection state (inference).

## Pure-Go implementations

| Package | Licence | Plain LZ77 decode exported? | Notes |
|---|---|---|---|
| `github.com/klauspost/compress/xpress` | BSD-3-Clause (the repository `LICENSE` also carries Apache-2.0 sections, for `gzhttp` and others, hence GitHub's "NOASSERTION") | **Yes**: `AppendDecompressed(out, in []byte) ([]byte, error)` | Added 31 Aug 2026 (#1195). Shipped in v1.20.0 and later; latest v1.21.0 (14 Dec 2026). Actively maintained, 5.7k stars. Ends a block on the [MS-XCA] end marker, not on a size. Accepts the LE32 escape. Caps output at 32 MiB per call. Also exports the Huffman variant. Scoot already pulls in klauspost/compress v1.19.2 indirectly, which predates `xpress`. |
| `github.com/jfjallid/go-smb/smb/compress` | MIT | No: `lz77Decompress` is unexported | Size-driven like [MS-SSAS]. Also has an encoder. SMB2 client library. |
| `github.com/PlakarKorp/go-smb` | ISC | No: under `internal/` | |
| `github.com/Velocidex/go-prefetch`, `Velocidex/go-ntfs` | Apache-2.0 | Huffman variant (prefetch, WOF) | Wrong variant. |
| `github.com/Velocidex/go-ese` | Apache-2.0 | No | Prints "LZXPRESS compression not supported currently". |
| `mike76-dev/sombrero`, `daxrs/dax-rs` (Rust) | AGPL-3.0 | | Licence unsuitable for a lift-out package. |

I read each library's source to confirm its variant. None of them parses the [MS-SSAS] 2.1.4 block framing. The only open-source code I found that does is pbi_scanner (C++, MIT).

### Sizing a from-scratch decoder (tested)

The probe's `decompressBlock` transcribes [MS-SSAS] 3.2.5 and adds only bounds checks: about 80 lines of Go. `decodeFrames` walks the 2.1.4 blocks in about 25 lines. Its checks:

- `TestSSASDecoderOnXCAVectors`: both plain-LZ77 examples in [MS-XCA] 3.1 decode exactly: the 26-letter alphabet, and `abc` repeated 100 times, which exercises the nibble, byte and LE16 length escapes.
- `TestKlauspostOnXCAVectors`: klauspost decodes the same vectors.
- `TestDifferentialRandom`: on 300,000 random inputs, wherever klauspost succeeds, the [MS-SSAS] decoder, given the same output length, produces identical bytes (2,460 streams compared; seed 1).
- `TestTerminationDiffers`, `TestFrames`: the two gaps above, on synthetic data.

Run it with `cd docs/research/xmla-response-compression-probe && go test -v ./...`. It is a separate module, so the repository's own `go test ./...` does not see it.

A production version needs an `io.Reader` stage between the unsealer and the rowset parser that buffers one block at a time, a block-size cap, a typed error for a corrupt block, and a fuzz test against klauspost as the oracle. Estimate: **about 250 lines including tests** (inference). The decoder is small enough that owning it beats taking a dependency whose end-of-block rule differs from the spec. klauspost can still be a test-only dependency.

## Binary XML, for completeness

[MS-BINXML] is a 31-page token format ("element and attribute names are declared once and … later referenced by numeric identifiers", values stored in binary). [MS-SSAS] 2.1.5 restricts it to a list of atomic types (verified). Three things make it a poor fit for the first cut and a doubtful one later:

- **Fidelity.** [MS-SSAS] 2.1.5 maps `xsd:decimal` to `SQL-MONEY`, which [MS-BINXML] 2.3.6 defines as an 8-byte integer with a fixed scale of 4. It also maps `xsd:double` to `SQL-REAL` (4 bytes in [MS-BINXML]) and `xsd:float` to `SQL-FLOAT` (8 bytes), which looks swapped (verified as text; what the server actually sends is unknown). Text XML carries the server's own decimal string. Since the acceptance bar is "numbers match a Windows client", a second value path is a risk to carry only for a measured gain (inference).
- **Dialect.** pbi_scanner reports that Power BI's binary rowsets use ordinal element names (`C00`, `C01`, …), so it probes the schema over `xml+xpress` first, and that it needed its own record decoders for an "SSAS 0xdf rowset stream" (third-party).
- **Diminishing return.** In pbi_scanner's measurement, `sx` alone gave 84 MB against `xml+xpress`'s 10 MB, and `sx+xpress` gave 4.5 MB (third-party). Most of the size win comes from compression. Binary XML's remaining win is mainly parse CPU.

## The gain on a wide rowset (inference throughout)

- **The payload compresses well.** A text XML rowset repeats `<row>`, the column element names and their closing tags in every row, and the tags often outweigh the values. LZ77 with an 8 KiB window turns each repeated tag into a 2–3-byte match. [MS-XCA] 1.3 and 1.5 aim the algorithm at "easily compressible textlike data … HTML, source code, or log files" and say it "heavily emphasizes low CPU cost". The one measurement I found is pbi_scanner's: a wide `EVALUATE` of hundreds of thousands of rows and about a dozen columns went from about 282 MB as `text/xml` to about 10 MB as `xml+xpress` (about 28×), and fetch time fell from about 28 s to about 5.5 s. Its profile split the remaining time as about 2.8 s network, 0.7 s decompression and 1.7 s parse (third-party, Power BI over HTTPS, not SSAS over TCP). On SSAS data I would plan on 5–20×, not 28×.
- **Where it pays.** The client's wall time is roughly the larger of wire time and parse time, since the fork streams. On a 1 Gbit/s LAN (about 110 MB/s), 1 GB of XML takes about 9 s on the wire, and a Go streaming XML tokenizer is likely in the same range or slower, so compression might save a few tens of percent. Over a VPN or WAN link of about 100 Mbit/s, the same 1 GB takes about 90 s on the wire, and compression could bring that under the parse time: a several-fold gain, with the most benefit on the several-GB acceptance case.
- **Side effects.** Sealing and unsealing (RC4 under NTLM) run over fewer bytes, on both ends. The client pays for decompression, which pbi_scanner measured at about a quarter of its network time.
- **How to measure.** The Actions runner hosts SSAS on `localhost` (#97), so it has no network to save. The Azure VM (#101), queried from outside Azure or over the VPN the real deployment uses, is where to measure. Compare the same query with `RESP_XPRESS` off and on, recording bytes on the wire and wall time.

## Recommendation

**Response compression: later, as the first follow-up after parity, with the seam in the first cut.**

The parity bar is "about the same time as the fork", and the fork does not compress, so the first cut does not need compression to pass. Adding a negotiation the prototype has not yet seen on a real server would put an unverified path in the way of parity. But the follow-up is small and fully specified, and it is likely the largest single speed-up available on a remote link. So the first cut should be shaped so that adding it touches one place:

1. Build the read path as **DIME ⟶ unseal ⟶ decode stage chosen by the message's DIME `TYPE` ⟶ rowset parser**, with `text/xml` as the only stage at first. Like the fork's `CheckNegotiated`, it fails with a clear error on any other type.
2. Keep the `OPTIONS` byte in one place, as a client setting, not a constant. The follow-up then sets `RESP_XPRESS` and leaves `REQ_*` and `RESP_SX` clear.
3. When the follow-up lands, it must accept a `text/xml` reply even after asking for compression, because the server may have `EnableCompression` off. It must also treat equal sizes as a stored block, cap the block size, and stop on `ORIGINAL_SIZE`.

**Binary XML: never, unless a measurement on the Azure VM shows the parser, not the wire, bounds a compressed run, and the decimal and double mapping is shown to match a Windows client.**

## What this means for other tickets

- **#102 (prototype on the Actions runner).** Cheap to add: one extra run with `RESP_XPRESS` set, dumping the unsealed bytes. That answers what [MS-SSAS] leaves open: whether SSAS answers with `application/xml+xpress` when `RESP_SX` is clear, the block sizes, whether equal sizes mean a stored block, the flag padding, and whether any `AuthenticateResponse` arrives compressed. It needs no decompressor in the client, only the dump.
- **#101 (Azure VM).** The VM is the only planned environment that can measure the gain, so the test plan should include a remote client.
- **#103 (rows into DuckDB) and #106 (chunking).** The decompressor is a streaming `io.Reader` stage over independent blocks of at most about 64 KiB, so it does not change the memory or streaming model. Nothing there needs to wait on this ticket.
- **#107 (testing without a server).** The [MS-XCA] vectors, synthetic 2.1.4 frames and a differential fuzz against klauspost cover the decoder offline. Captures from #102 would add real frames, provided they hold no real names (map privacy rule).
- **#99 and the fork's notes.** [MS-SSAS] 2.1.3, 2.1.4 and 3.2.4 document the sealed frame, the compression block and their order. The fork's line that [MS-SSAS] "does not document this layer" is out of date, as #100 also found.
