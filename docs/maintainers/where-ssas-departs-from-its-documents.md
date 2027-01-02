# Where SSAS departs from its documents

For the maintainer of the SSAS reader: each place where a real SSAS server does not do what Microsoft's published documents say, where the documents allow something scoot refuses on purpose, or where two of the documents disagree, and how such a ruling is recorded.

Scoot reads an SSAS server's replies from three of Microsoft's documents: [MS-SSAS], [MS-BINXML] and [MS-XCA]. Where a document and the server disagree, scoot reads the server (ADR 0030). This page is the list of those places, so that nobody takes one for a bug and "corrects" it from the document.

## How a ruling is recorded

The cases under `internal/xmla/testdata/documents/` are made from Microsoft's documents and, for the binary XML decoder, the decoder's interface, by an author who has not seen scoot's reader (`internal/xmla/testdata/documents/README.md`). When one fails and the documents do not settle who is wrong, the owner rules one of three ways:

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

The case is marked and kept, never deleted or edited: its name goes in the table of rulings in the test that runs it (`decompressRulings` in `internal/xmla/documents_test.go` for the decompressor, `binxmlRulings` in `internal/xmla/binxml/documents_test.go` for the binary XML decoder), with its ruling. A case ruled refused by design then passes when scoot refuses it, and a case ruled a departure passes when scoot's result is not the documents'.

A departure known before any case met it is recorded the same way, without a case.

## Departures

### `xsd:double` and `xsd:float` are the other way round

- **The document.** [MS-SSAS] section 2.1.5, the table of binary XML data types, gives `xsd:double` as `SQL-REAL` and `xsd:float` as `SQL-FLOAT`. In [MS-BINXML] `SQL-REAL` is 4 bytes and `SQL-FLOAT` is 8.
- **The server.** SSAS 2022 sends a column declared `xsd:double` as `SQL-FLOAT`, 8 bytes, and one declared `xsd:float` as `SQL-REAL`, 4 bytes. The two rows of the table are the wrong way round.
- **The reason.** A double read as 4 bytes would be another number. The server's pairing is also the one that loses nothing: a double is 8 bytes on the wire.
- **The capture.** The run of #572, on branch `research/ssas-binxml`: two decoders written apart read 96 statements, 47 on Multidimensional and 49 on Tabular, with the server's pairing. In the run of #578, on branch `ssas-readers/578`, Microsoft's native provider handed over the same cells from the same bytes. An `xsd:float` was seen in two places in each mode: a cell of an MDX statement (#572), and the column `POPULARITY` of the server's own list of databases (#578).
- **The case.** None: a case of the decoder's gives a value's type on the wire and never the type a column is declared, so none meets the table. `ssas-message` holds a value of each type the table lists, `SQL-REAL` in 4 bytes and `SQL-FLOAT` in 8 as [MS-BINXML] has them, and the decoder reads it. `TestSQLFloatIs8BytesAndSQLRealIs4` in `internal/xmla/binxml` holds the decoder to the two sizes.

### A block whose two sizes are equal is stored

- **The document.** [MS-SSAS] section 2.1.4 gives a compression data block an original size, a compressed size and "Compressed data", and section 3.2.5 gives the one algorithm that decompresses it. The documents know no block that holds its bytes as they are, whatever its two sizes.
- **The server.** SSAS 2022 sends a block that would not shrink with its two sizes equal and its data the original bytes. Scoot reads every block of equal sizes as stored: it cannot tell another case, and none was seen.
- **The reason.** Read by the algorithm, a stored block's first four bytes would be taken for a flag word and the result would be other bytes, or none.
- **The capture.** The run of #549, on branch `research/ssas-compressed-capture`: every block of equal sizes in the replies of both server modes was the original bytes, and the replies decompressed so were the uncompressed replies byte for byte. The recorded block `internal/xmla/testdata/blocks/stored.block` is one, recorded again from a server.
- **The case.** `compressed-size-equals-original-size`: seven bytes that the documents read as a flag word, a literal and a match, seven bytes of `a`. Scoot gives the seven bytes as they are.

## Refused by design

### Data left in a block after its original size is reached

- **The document.** The algorithm of [MS-SSAS] section 3.2.5 stops when it has made as many bytes as the block's original size, and does not look at what is left of the block's data.
- **What scoot refuses.** A compressed block with data left then, by the block's number. One ending is read: exactly four bytes, where every flag of the last flag word read has been used. What those four hold is not looked at.
- **The reason.** A block has no checksum. One that gives a lower original size than its data holds would be read short, and its rows would come out wrong or missing with no error.
- **What the server sends.** SSAS 2022 leaves nothing, or four bytes of ones after a flag word that is used up. `TestLiveTheCompressedBlocksAreRecorded` holds every compressed block of its replies to that, in both server modes, and in Actions run 53251899206 the whole live suite was read with the refusal in place.
- **The cases.** `trailing-bytes-after-last-item`, whose block holds five bytes more than the algorithm reads, and `block-after-trailing-bytes`. The owner ruled on 2 January 2027.

### A block of more than 16 MiB

- **The document.** [MS-SSAS] section 2.1.4 gives the original size and the compressed size 32 bits each, and no limit.
- **What scoot refuses.** A block that says more than 16 MiB of original data, or more than twice that compressed, by its number.
- **The reason.** A block is held in memory whole, and no size read from the wire is trusted that far. SSAS 2022 was never seen to put more than 65,535 bytes of original data in a block.
- **The case.** None: the largest block of the cases holds 200,000 bytes. The owner kept the limit on 2 January 2027.

### A document type declaration

- **The document.** [MS-BINXML] section 2.1.3 gives a document a document type declaration after its header: `DOCTYPEDECL-TOKEN`, a name, and the system identifier, the public identifier and the internal subset if there are any.
- **What scoot refuses.** A document that holds `DOCTYPEDECL-TOKEN`, at the token's byte: "a document type declaration is not read".
- **The reason.** The tree the decoder returns has no place for one, and nothing scoot reads from a reply is in one. A declaration's internal subset is a language of its own, and a reader that does not need it is safer without it.
- **What the server sends.** None was seen. The reader of #572, on branch `research/ssas-binxml`, refused the token too, and read the replies to 96 statements, 47 on Multidimensional and 49 on Tabular.
- **The case.** The decoder's interface, `internal/xmla/binxml/binxml.go`, says the refusal, and the documents' cases are made with it: a case that holds a declaration expects to be refused, so none needs a ruling. `TestWhatIsRefusedOnPurpose` in `internal/xmla/binxml` holds the decoder to it. The owner agreed on 2 January 2027.

### A nested document

- **The document.** [MS-BINXML] section 2.1.9 lets a document hold another, whole, between `NEST-TOKEN` and `ENDNEST-TOKEN`, with tables of names of its own.
- **What scoot refuses.** A document that holds `NEST-TOKEN`, at the token's byte: "a nested document is not read".
- **The reason.** The tree has no place for one. A nested document has its own header and its own version, and by the document's note 25 Microsoft's parser reads the rest of the outer document by the inner one's version: a rule no reply that was seen needs scoot to follow.
- **What the server sends.** None was seen, in the same run of #572.
- **The case.** As for a document type declaration: the interface says it, the cases expect it, and `TestWhatIsRefusedOnPurpose` holds the decoder to it. The owner agreed on 2 January 2027.

### An extension, in a reply's rows

- **The document.** [MS-BINXML] section 2.1.10 gives a document extensions, each `EXTN-TOKEN`, a length and that many bytes, and says a parser that does not know an extension must read past it.
- **What scoot refuses.** A statement's reply that holds `EXTN-TOKEN`, at the token's byte: "an extension is not read". Only the reader of a reply's rows refuses it: `Decode` reads past one, as the document says, and so does a `Reader` that is not told to refuse (`Reader.RefuseExtensions`).
- **The reason.** What is inside an extension's length is not read. Among the rows of a reply, one byte could so hide rows, and the result would be shorter with no error.
- **What the server sends.** SSAS was never seen to send one: none is in the 185 binary replies of the captures of #572.
- **The case.** None is ruled: the documents' cases with an extension are read by `Decode`, and by a `Reader` that is not told, as they expect. `TestAReaderToldToRefusesAnExtension` in `internal/xmla/binxml` holds the refusal, and `TestAnExtensionTokenAmongTheRowsIsRefusedByName` in `internal/xmla` holds the row reader to it. The owner ruled on 2 January 2027.

### An unpaired surrogate, a namespace declaration's value of another type, and version 0

- **The document.** Each is a choice the document leaves to a parser. [MS-BINXML] section 2.3.8 says text SHOULD be valid UTF-16, and a parser MAY not check it. By section 2.1.7 a parser MAY accept a namespace declaration's value of other types than `SQL-NVARCHAR`, `SQL-NCHAR` and `SQL-NTEXT`. By section 2.1.1 it MAY read version 0 as version 1.
- **What scoot refuses.** All three, and it takes none of these choices:
  - text that holds a surrogate without its pair, at the surrogate, in a value, a name, a comment or any other text: "is not well-formed UTF-16: a surrogate without its pair";
  - a namespace declaration with a value of another type, at the value's token: "a namespace declaration's value is an SQL-INT: it is an SQL-NVARCHAR, an SQL-NCHAR or an SQL-NTEXT";
  - a document of version 0, at its version: "version 0: a document is of version 1 or 2".
- **The reason.** Scoot's text is UTF-8, which has no form for an unpaired surrogate: to read one, scoot would have to put another character in its place, and the change would be silent. The other two are forms no reply was seen in, and a reply that held one would not be what scoot was tested to read.
- **What the server sends.** None of the three was seen. The decoder read the 185 binary replies of the run of #572 by hand on 2 January 2027: each is of version 1, and each attribute's value is an `SQL-NCHAR`. No statement was tried that could make a string with an unpaired surrogate.
- **The cases.** As for a document type declaration: the decoder's interface says each, and the cases expect it, so none needs a ruling. `sql-nvarchar-lone-high-surrogate`, `declaration-value-sql-int` and `version-0` are three of them. `TestAValueThatBreaksARuleIsRefused`, `TestNamespaces` and `TestTheHeader` in `internal/xmla/binxml` hold the decoder to them. The owner agreed on 2 January 2027.

### A name of more than 1 MiB, more than 65,536 names, more than 16 MiB of names, and elements more than 256 deep

- **The document.** [MS-BINXML] gives a name's length 31 bits, and gives the number of names and nesting no limit. Its section 2 lets a parser set limits of its own.
- **What scoot refuses.**
  - The definition of a name longer than 1 MiB as it is stored, which is 524,288 UTF-16 code units, at the byte of its length and before any of its text is read.
  - The definition after 65,536 names and qnames, counted together, between two flushes, at its token.
  - The definition of a name that would take the names past 16 MiB together, as they are stored, between two flushes, at the byte of its length and before any of its text is read.
  - An element inside 256 open ones, at its token.
- **The reason.** Names are kept until a flush or the reply's end, and an open element until it ends, and no length read from the wire is trusted that far. So what the decoder's two tables of names hold is bounded in number and in size. A flush empties both tables, and the decoder keeps none of the old names. 1 MiB is the bound the text reader puts on a tag. A value is not a name and has no bound. An element's text has none in text XML either; an attribute's value has none here, where the text reader bounds it with the rest of its tag.
- **What the server sends.** Nothing near a limit. The decoder read the 185 binary replies of the run of #572 by hand on 2 January 2027: the deepest nests 10 deep, the longest name has 57 characters, and none defines more than 82 names, 73 qnames or 2,048 bytes of names. 14 of them are in `internal/xmla/testdata/binary/`, and `TestARealReplyIsReadAsItsTextTwin` reads each. The recorded text replies, written in binary XML by the fake server, are read with the four limits in place (`TestEachReplyOfTheFakeServerIsReadAsItsTextTwin`).
- **The case.** None: the cases' page lets no case nest more than 100 deep and no file be larger than 1 MiB. The deepest, `nested-100-deep`, is read. `TestANameIsBoundedAt1MiB`, `TestTheNamesOfADocumentAreBoundedAt65536`, `TestTheNamesOfADocumentAreBoundedAt16MiBTogether` and `TestNestingIsBounded` in `internal/xmla/binxml` hold the four figures, and `TestAFlushKeepsNoNameReachable` the flush. The owner set the two limits on the names together on 2 January 2027.

## Where two documents disagree

### A 16-bit length below 22

A match too long for the shorter forms has its length in 16 bits. From 22 up, [MS-SSAS] and [MS-XCA] read the same length from them. Below 22 they do not:

| The 16 bits | [MS-SSAS] section 3.2.5 | [MS-XCA] section 2.4.4 |
|---|---|---|
| 1 to 21 | The length is the 16 bits plus 3 | An error |
| 0 | The length is 3 | A 32-bit length follows |

- **What scoot does.** It follows [MS-SSAS], which is the document of this protocol.
- **The second decoder of the tests,** `klauspost/compress/xpress`, follows [MS-XCA]. The two are therefore compared on blocks that a server or the fake server wrote, and not on any bytes at all.
- **The server.** Neither value was found in a block from SSAS 2022: the two decoders read every compressed block of `TestLiveTheCompressedBlocksAreRecorded`'s replies to the same bytes, in both server modes.
- **The cases.** `match-length-24-in-16-bits`, `match-length-11-in-16-bits` and `match-length-3-in-16-bits` hold scoot to its reading.

## Where the documents are silent

Not rulings: the documents say nothing, and scoot does what SSAS 2022 was seen to do (the spec of the SSAS reader, section 4; the run of #549 on branch `research/ssas-compressed-capture`, and the blocks under `internal/xmla/testdata/blocks/`, recorded again from a server). A case of the documents' that meets one of these is raised and ruled on like any other.

- **A block ends where its compressed size says.** The algorithm of section 3.2.5 stops when the output is whole. The server's last flag word has ones in its unused bits, and when the last flag word is used up exactly, four more bytes of ones follow it inside the compressed size. Scoot finds the next block by the compressed size. What else may be left inside it is [refused](#data-left-in-a-block-after-its-original-size-is-reached).
- **A block larger compressed than original** was never seen from a server, which stores a block that would grow. The documents make it compressed data like any other, and scoot reads it so: the owner ruled scoot wrong to refuse it, when 50 of the documents' cases held one.
