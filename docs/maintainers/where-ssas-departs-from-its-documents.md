# Where SSAS departs from its documents

For the maintainer of the SSAS reader: each place where a real SSAS server does not do what Microsoft's published documents say, or where the documents allow something scoot refuses on purpose, and how such a ruling is recorded.

Scoot reads an SSAS server's replies from three of Microsoft's documents: [MS-SSAS], [MS-BINXML] and [MS-XCA]. Where a document and the server disagree, scoot reads the server (ADR 0030). This page is the list of those places, so that nobody takes one for a bug and "corrects" it from the document.

## How a ruling is recorded

The cases under `internal/xmla/testdata/documents/` are made from the documents alone, by an author who has not seen scoot's reader (`internal/xmla/testdata/documents/README.md`). When one fails and the documents do not settle who is wrong, the owner rules one of three ways:

| Ruling | What happens |
|---|---|
| Scoot is wrong | Scoot is fixed. Nothing is recorded here |
| The server departs from the documents | Scoot reads the server. The departure gets an entry under [Departures](#departures) |
| Refused by design | The documents allow it and scoot refuses it on purpose. The refusal gets an entry under [Refused by design](#refused-by-design) |

An entry says:

- **the document and its section,** and what it says there;
- **what the server does,** or what scoot refuses;
- **the reason;**
- **for a departure, the capture that shows it:** the run, the branch or the fixture in which a real server was seen to do it. A departure nobody has seen a server make is not one;
- **the case,** by its name, when a case of the documents' brought it up.

The case is marked and kept, never deleted or edited: its name goes in the table of rulings in the test that runs it (`decompressRulings` in `internal/xmla/documents_test.go` for the decompressor), with its ruling. A case ruled refused by design then passes when scoot refuses it, and a case ruled a departure passes when scoot's result is not the documents'.

A departure known before any case met it is recorded the same way, without a case.

## Departures

### `xsd:double` and `xsd:float` are the other way round

- **The document.** [MS-SSAS] section 2.1.5, the table of binary XML data types, gives `xsd:double` as `SQL-REAL` and `xsd:float` as `SQL-FLOAT`. In [MS-BINXML] `SQL-REAL` is 4 bytes and `SQL-FLOAT` is 8.
- **The server.** SSAS 2022 sends a column declared `xsd:double` as `SQL-FLOAT`, 8 bytes, and one declared `xsd:float` as `SQL-REAL`, 4 bytes. The two rows of the table are the wrong way round.
- **The reason.** A double read as 4 bytes would be another number. The server's pairing is also the one that loses nothing: a double is 8 bytes on the wire.
- **The capture.** The run of #572, on branch `research/ssas-binxml`: two decoders written apart read 96 statements in both server modes with the server's pairing. In the run of #578, on branch `ssas-readers/578`, Microsoft's native provider handed over the same cells from the same bytes.
- **The case.** None yet: the binary reader arrives after this page.

### A block whose two sizes are equal is stored

- **The document.** [MS-SSAS] section 2.1.4 gives a compression data block an original size, a compressed size and "Compressed data", and section 3.2.5 gives the one algorithm that decompresses it. The documents know no block that holds its bytes as they are, whatever its two sizes.
- **The server.** SSAS 2022 sends a block that would not shrink with its two sizes equal and its data the original bytes. Scoot reads every block of equal sizes as stored: it cannot tell another case, and none was seen.
- **The reason.** Read by the algorithm, a stored block's first four bytes would be taken for a flag word and the result would be other bytes, or none.
- **The capture.** The run of #549, on branch `research/ssas-compressed-capture`: every block of equal sizes in the replies of both server modes was the original bytes, and the replies decompressed so were the uncompressed replies byte for byte. The recorded block `internal/xmla/testdata/blocks/stored.block` is one, recorded again from a server.
- **The case.** `compressed-size-equals-original-size`: seven bytes that the documents read as a flag word, a literal and a match, seven bytes of `a`. Scoot gives the seven bytes as they are.

## Refused by design

None yet.

## Where the documents are silent

Not rulings: the documents say nothing, and scoot does what SSAS 2022 was seen to do (the spec of the SSAS reader, section 4; the run of #549 on branch `research/ssas-compressed-capture`, and the blocks under `internal/xmla/testdata/blocks/`, recorded again from a server). A case of the documents' that meets one of these is raised and ruled on like any other.

- **A block ends where its compressed size says.** The algorithm of section 3.2.5 stops when the output is whole. The server's last flag word has ones in its unused bits, and when the last flag word is used up exactly, four more bytes of ones follow it inside the compressed size. Scoot finds the next block by the compressed size, and does not look at what the algorithm left unread.
- **A block larger compressed than original** was never seen from a server, which stores a block that would grow. The documents make it compressed data like any other, and scoot reads it so: the owner ruled scoot wrong to refuse it, when 50 of the documents' cases held one.
- **The size of a block.** The documents give the original size 32 bits and no limit. The server was never seen to put more than 65,535 bytes of original data in a block. Scoot reads a block of up to 16 MiB of original data, and of up to twice that compressed, and refuses a larger one by its number.
