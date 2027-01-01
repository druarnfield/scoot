# Cases made from Microsoft's documents

The files in the folders beside this page are test cases for a reader of the SQL Server Analysis Services protocol. Each case is made from Microsoft's published documents and from nothing else, by a program whose author has not seen the reader. The reader's own tests run every case.

This page says what a case is, so that someone who has only this page and the documents can make one.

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
- Every case is a message the documents say can be decompressed. The test passes a case when the function returns the bytes of `.original` and no error.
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
