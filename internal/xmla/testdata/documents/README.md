# Cases made from Microsoft's documents

The files in the folders beside this page are test cases for a reader of the SQL Server Analysis Services protocol. Each case is made from Microsoft's published documents and from what this page describes, and from nothing else, by a program whose author has not seen how the reader works. The reader's own tests run every case.

This page says what a case is, so that someone who has only this page, the one file it hands over and the documents can make one.

## The decompressor

The protocol lets a message be compressed: [MS-SSAS] section 2.1.4 lays out the compression data blocks a compressed message is made of, and section 3.2.5 gives the algorithm that decompresses a block.

The reader's decompressor is one function, bytes in and bytes out:

```go
// Decompress returns the original bytes of a compressed message.
//
// message is the whole of a message's data once the layers below compression
// are gone: the compression data blocks of [MS-SSAS] 2.1.4, one after
// another, and nothing else. No DIME record and no encryption data block is
// in it.
//
// The result is what the blocks decompress to by the algorithm of
// [MS-SSAS] 3.2.5, joined in the order of the blocks. A message the function
// does not read gives an error and no bytes.
func Decompress(message []byte) ([]byte, error)
```

### A case

A case of the decompressor is two files with one name, in the folder `decompress`:

| File | What it holds |
|---|---|
| `decompress/<name>.compressed` | The argument: a message as the function's comment describes it. One block or many |
| `decompress/<name>.original` | The result the documents give for it: the bytes of the message before it was compressed |

- `<name>` is made of lower-case letters, digits and hyphens, and says what the case tries: `one-literal`, `match-overlaps-itself`, `two-blocks`.
- A file holds the bytes themselves: no header, no encoding as text, no line ending added. An `.original` file may be empty.
- Every case is a message the documents say can be decompressed. The test passes a case when the function returns the bytes of `.original` and no error, unless the case was ruled on: then it passes by its ruling.
- A case tries one thing where it can. Many small cases say more than one large one when a case fails.
- A file is at most 1 MiB, and all the cases together at most 8 MiB: they are committed to a repository.

The documents give the algorithm that decompresses and leave the one that compresses open. So the compressor is yours to write, and a case may hold any block the algorithm of 3.2.5 reads, not only the blocks one compressor would choose to write.

### The program that makes the cases

The cases are written by a Go program, in a module of its own that imports the standard library only.

- `go run . <folder>`, run in the module's folder, writes every case under `<folder>`, making `<folder>/decompress` if it is not there. It writes nothing anywhere else.
- It writes the same bytes on every run, on any machine: no clock, and no random number without a fixed seed. A check runs the program and compares what it writes with the committed cases, file for file.
- It prints one line for each case it wrote, and ends with a status other than zero if it could not write one.

### When a case fails

The author of a failed case is handed its name, the bytes that were expected and what the function returned: bytes, or an error's text. Whether the case or the function is wrong is worked out from the documents. Where the documents do not settle it, the case is raised and ruled on, and it is kept whatever the ruling.

## The binary XML decoder

The protocol lets a message be binary XML: [MS-SSAS] section 2.1.5 takes it up, and [MS-BINXML], "SQL Server Binary XML Structure", gives the format. Section numbers below are [MS-BINXML]'s.

The reader's decoder is one function, the bytes of a document in and a tree out:

```go
func Decode(document []byte) (*Document, error)
```

It is in the Go file `binxml.go`, which is handed over with this page. That file is the other half of this description, and it is to be read whole:

- **The comment at its top** says what the tree holds and what it leaves out, which choice the decoder takes wherever the document leaves a parser one, and the two things the grammar allows that the decoder refuses on purpose.
- **Its types** are the tree: `Document`, `XMLDecl`, `Element`, `Attribute`, `QName`, the kinds of content, and `Value`, an atomic value with its type and its decoded value.
- **`Error`** is what `Decode` returns for a document it refuses.

The file has no decoder in it, and this page says nothing of how one is built.

### A case

A case of the decoder is two files with one name, in the folder `binxml`:

| File | What it holds |
|---|---|
| `binxml/<name>.binxml` | The argument: the bytes of one binary XML document |
| `binxml/<name>.json` | The result the documents give for it, with the choices of `binxml.go`: the tree, or a refusal |

- `<name>` is made of lower-case letters, digits and hyphens, and says what the case tries: `one-element`, `name-defined-between-values`, `version-3`.
- A `.binxml` file holds the bytes themselves: no header, no encoding as text, no line ending added. It may be empty.
- A `.json` file is one JSON object in UTF-8, in the form below. How it is laid out in lines and spaces is yours to choose.
- A case tries one thing where it can. Many small cases say more than one large one when a case fails.
- A file is at most 1 MiB, and all the files of the folder together at most 8 MiB: they are committed to a repository.
- No case nests elements more than 100 deep. The decoder bounds the depth, as section 2 lets a parser, and its bound is not under 100.

The documents leave a writer many choices: where a name is defined, whether defined names are flushed, whether an extension is written, which of several types carries a value. A case may take any of them. A case may be a document no writer would choose to write, so long as the grammar allows it, and it may be a document the grammar does not allow, when what the case expects is a refusal.

### The expected tree

The tree of `binxml.go`, as JSON. Every key named here is always there, and there is no other key.

The document:

```json
{"version": 1, "xmldecl": null, "content": []}
```

| Key | What it holds |
|---|---|
| `version` | `Document.Version`: the number 1 or 2 |
| `xmldecl` | `Document.XMLDecl`: `null` when the document has no XML declaration, and otherwise the object below |
| `content` | `Document.Content`: an array of nodes, in the document's order |

The XML declaration (2.1.2):

```json
{"version": 1, "xmldecl": {"version": "1.0", "encoding": null, "standalone": "unspecified"}, "content": []}
```

| Key | What it holds |
|---|---|
| `version` | The first textdata, a string |
| `encoding` | The textdata after ENCODING-TOKEN, a string, or `null` when the declaration has no ENCODING-TOKEN |
| `standalone` | `"unspecified"`, `"yes"` or `"no"`, for the bytes 0, 1 and 2 |

A node is an object, and it is one of five kinds. The key that only its kind has (`element`, `type`, `cdata`, `comment`, `pi`) says which:

| Kind | Written as |
|---|---|
| An element (2.1.6) | `{"element": QNAME, "attributes": [ATTRIBUTE, ...], "content": [NODE, ...]}` |
| An atomic value (2.3, 2.4) | `{"type": "SQL-INT", "value": 7}`: the type by the grammar's name for it, and the value as the table of values below spells it |
| A CDATA section (2.1.8) | `{"cdata": "text"}`: the text of its chunks, joined in order |
| A comment (2.1.4) | `{"comment": "text"}` |
| A processing instruction (2.1.4) | `{"pi": "target", "data": "text"}`: the name and the textdata |

- `QNAME` is a qname as it was defined (2.2.3), three strings: `{"uri": "ns", "prefix": "p", "local": "name"}`. A name whose number is 0 is the empty string, `""`.
- `ATTRIBUTE` is `{"name": QNAME, "values": [VALUE, ...]}`, where each `VALUE` is an atomic value, written as the atomic value of the table above. An attribute with no atomic value has `"values": []`.
- An element with no attribute has `"attributes": []`, and one with no content has `"content": []`.

A string of the tree is written as a JSON string. JSON lets any character be written as itself or as an escape (`"\u0000"`, `"\ud83d\ude00"`), and either way names the same string.

The example of section 3.1 is this tree:

```json
{
  "version": 1,
  "xmldecl": null,
  "content": [
    {"element": {"uri": "", "prefix": "", "local": "root"}, "attributes": [], "content": [
      {"type": "SQL-NVARCHAR", "value": "\n\t"},
      {"pi": "pi", "data": "text"},
      {"type": "SQL-NVARCHAR", "value": "\n\t"},
      {"comment": "comment"},
      {"type": "SQL-NVARCHAR", "value": "\n"}
    ]}
  ]
}
```

And the element of section 3.2, `<prefix:localName xmlns:prefix="ns"/>`, where the declaration's value is written as an SQL-NVARCHAR, is the one node of this tree:

```json
{"version": 1, "xmldecl": null, "content": [
  {"element": {"uri": "ns", "prefix": "prefix", "local": "localName"},
   "attributes": [
     {"name": {"uri": "", "prefix": "xmlns:prefix", "local": ""}, "values": [{"type": "SQL-NVARCHAR", "value": "ns"}]}
   ],
   "content": []}
]}
```

### The values

Every atomic type of the grammar has a spelling. Three rules hold throughout:

- **An integer that fits 32 bits is a JSON number,** in decimal digits: no fraction, no exponent, no leading zero, no sign but a minus, and zero is `0`.
- **An integer that may not fit 53 bits is a JSON string** of the same decimal digits, since a JSON number may not carry it exactly: `"-9223372036854775808"`. The table says which types these are, and such a type is a string whatever its value.
- **Bytes are a JSON string** of two hexadecimal digits a byte, in upper case, in the order the bytes are stored: `"42ACEF"`. No bytes is `""`.

| Type | The value is written as | Example of `"value"` |
|---|---|---|
| `SQL-TINYINT`, `SQL-SMALLINT`, `SQL-INT` | The integer, a number | `-128` |
| `SQL-BIGINT` | The integer, a string | `"9223372036854775807"` |
| `XSD-BYTE`, `XSD-UNSIGNEDSHORT`, `XSD-UNSIGNEDINT` | The integer, a number | `255` |
| `XSD-UNSIGNEDLONG` | The integer, a string | `"18446744073709551615"` |
| `SQL-BIT` | The byte, a number from 0 to 255 | `1` |
| `XSD-BOOLEAN` | `true` or `false` | `true` |
| `SQL-REAL`, `SQL-FLOAT` | The number, a string: see below | `"1.5"` `"-0"` `"NaN"` `"-Infinity"` |
| `SQL-MONEY` | The stored integer (the money times 10,000), a string | `"103001"` |
| `SQL-SMALLMONEY` | The stored integer (the money times 10,000), a number | `103001` |
| `SQL-DECIMAL`, `SQL-NUMERIC`, `XSD-DECIMAL` | An object of the four parts of 2.3.5. `negative` is `true` when the sign byte is 0. `value` is the stored integer, a string, whatever its size | `{"precision": 6, "scale": 4, "negative": false, "value": "200030"}` |
| `SQL-NVARCHAR`, `SQL-NCHAR`, `SQL-NTEXT` | The text, a string | `"a b"` |
| `SQL-CHAR`, `SQL-VARCHAR`, `SQL-TEXT` | An object: the code page's number, and the bytes after it, not decoded | `{"codepage": 1252, "bytes": "E9"}` |
| `SQL-VARBINARY`, `SQL-BINARY`, `SQL-IMAGE`, `SQL-UDT`, `XSD-BINHEX`, `XSD-BASE64` | The bytes | `"42ACEF"` |
| `SQL-UUID` | The 16 bytes, in the order stored | `"000102030405060708090A0B0C0D0E0F"` |
| `SQL-DATETIME` | An object: `dayticks` is the DateTicks of 2.3.14 and `timeticks` the TimeTicks, both numbers | `{"dayticks": 45000, "timeticks": 1080000}` |
| `SQL-SMALLDATETIME` | An object: `dayticks` is the SmallDateTicks and `timeticks` the SmallTimeTicks, both numbers | `{"dayticks": 45000, "timeticks": 60}` |
| `XSD-DATE` | An object of the formula's Year, Month, Day and TimeZoneAdj (2.3.11), all numbers. `timezoneadj` is in minutes, with the sign the formula gives it | `{"year": 2003, "month": 11, "day": 9, "timezoneadj": 270}` |
| `XSD-DATETIME` | An object of the formula's seven parts (2.3.12), all numbers | `{"year": 2003, "month": 11, "day": 9, "hour": 23, "minutes": 59, "seconds": 58, "milliseconds": 999}` |
| `XSD-TIME` | An object of the formula's four parts (2.3.13), all numbers | `{"hour": 23, "minutes": 59, "seconds": 58, "milliseconds": 999}` |
| `XSD-DATE2` | The SqlDate (2.4.1), a number | `730000` |
| `XSD-DATETIME2`, `XSD-TIME2` | An object of the SqlDateTime2 (2.4.2), as stored: `precision` is the first byte of the SqlTime, a number; `time` is the SqlTime's integer, a string; `date` is the SqlDate, a number | `{"precision": 7, "time": "863999999999", "date": 730000}` |
| `XSD-DATETIMEOFFSET` | The same three, and `timezone`, the SqlTimeZone (2.4.3), a number | `{"precision": 3, "time": "86399999", "date": 730000, "timezone": -300}` |
| `XSD-DATEOFFSET` | An object of `date` and `timezone` alone: the document has the SqlTime ignored | `{"date": 730000, "timezone": 60}` |
| `XSD-TIMEOFFSET` | An object of `precision`, `time` and `timezone` alone: the document has the SqlDate ignored | `{"precision": 0, "time": "86399", "timezone": 0}` |
| `XSD-QNAME` | The qname, as `QNAME` above | `{"uri": "ns", "prefix": "p", "local": "name"}` |

**A floating point number** (`SQL-REAL`, `SQL-FLOAT`) is always a string, and is one of:

- `"NaN"`, for any NaN. The test takes one NaN for another;
- `"Infinity"` or `"-Infinity"`;
- a decimal number: digits, then if you like a point and more digits, then if you like `e` or `E` and an exponent, with a minus in front of a negative number. `"1.5"`, `"-2.5e-3"`, `"1E+30"`.

A decimal number names the value of the type that is nearest to it, so the shortest digits that name the value are enough and more digits do no harm: `"0.1"` is the `SQL-FLOAT` nearest to one tenth. For an `SQL-REAL` it is the nearest value of 4 bytes. Negative zero is `"-0"`, and it is not the value `"0"`. A decimal number past the largest value of its type is not a spelling: an infinity is written by its name.

### An expected refusal

A case whose document the decoder must refuse has this in its `.json`, and nothing else:

```json
{"refused": "the version byte is 3, and 2.1.1 has it 1 or 2"}
```

The string says which rule the document breaks and in which section, for the person who reads a failure. The test does not compare it with the decoder's words.

A document is expected to be refused when:

- it does not follow the grammar or a rule of section 2 that a parser MUST hold it to;
- or the comment at the top of `binxml.go` says the decoder refuses it: a choice listed there, a document type declaration, a nested document.

### What the test does with a case

It gives the bytes of `.binxml` to `Decode`.

- **Where the case expects a tree,** it passes when `Decode` returns no error and a tree that is the expected one: the same nodes in the same order, and each value of the same type and the same value.
- **Where the case expects a refusal,** it passes when `Decode` returns an error, whatever its words and wherever it names.

### The program that makes the cases

The cases are written by the program that writes the decompressor's, and the rules of "The program that makes the cases" above hold for them too. `go run . <folder>` also writes every case of the decoder, under `<folder>/binxml`, making that folder if it is not there.

### When a case fails

The author of a failed case is handed its name, what was expected and what `Decode` returned: the tree, as JSON in the form of this page, or the error's text, which names the byte of the document where it was refused. Whether the case or the decoder is wrong is worked out from the documents and from `binxml.go`. Where they do not settle it, the case is raised and ruled on, and it is kept whatever the ruling.
