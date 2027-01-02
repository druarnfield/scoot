package xmla_test

// Compression blocks as real SSAS sends them (spec #581, section 4, and its
// Testing Decisions, "The decode stage"): the blocks recorded under
// testdata/blocks, the live test that records them again, and a second
// decoder, klauspost/compress/xpress, that every block is read by as well.
// The second decoder is a test's dependency only.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/klauspost/compress/xpress"

	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

const blocksDir = "testdata/blocks"

// The kinds of block that are recorded, each the name of its file less
// ".block": a stored block, and a compressed block for each number of bits
// its last flag word leaves unused. With none left the flag word is used up
// exactly, and four bytes of ones follow it: the extra word.
const storedBlock = "stored"

func flagsLeft(unused int) string { return fmt.Sprintf("flags-left-%02d", unused) }

func blockKinds() []string {
	kinds := []string{storedBlock}
	for unused := range 32 {
		kinds = append(kinds, flagsLeft(unused))
	}
	return kinds
}

// lastFlagWord walks a block's data as the algorithm of [MS-SSAS] 3.2.5
// does, keeping no output, until original bytes are accounted for. It says
// how many bytes of the data that read, the last flag word read and how many
// of its bits were not used. It is written apart from the decompressor, so
// that the two can disagree.
func lastFlagWord(data []byte, original int) (read int, flags uint32, unused int, err error) {
	short := errors.New("the data ends before the original size is reached")
	need := func(n int) bool { return len(data)-read >= n }
	var nibble byte
	haveNibble := false
	for made := 0; made < original; {
		if unused == 0 {
			if !need(4) {
				return 0, 0, 0, short
			}
			flags, unused = binary.LittleEndian.Uint32(data[read:]), 32
			read += 4
		}
		unused--
		if flags>>unused&1 == 0 {
			if !need(1) {
				return 0, 0, 0, short
			}
			read, made = read+1, made+1
			continue
		}
		if !need(2) {
			return 0, 0, 0, short
		}
		length := int(binary.LittleEndian.Uint16(data[read:])) & 7
		read += 2
		if length == 7 {
			if haveNibble {
				length, haveNibble = int(nibble>>4), false
			} else {
				if !need(1) {
					return 0, 0, 0, short
				}
				nibble, haveNibble = data[read], true
				length = int(nibble & 15)
				read++
			}
			if length == 15 {
				if !need(1) {
					return 0, 0, 0, short
				}
				length = int(data[read])
				read++
				if length == 255 {
					if !need(2) {
						return 0, 0, 0, short
					}
					length = int(binary.LittleEndian.Uint16(data[read:])) - 22
					read += 2
				}
				length += 15
			}
			length += 7
		}
		made += length + 3
	}
	return read, flags, unused, nil
}

// aBlock is one block, kept.
type aBlock struct {
	original int
	data     []byte
	plain    []byte
}

// wire is the block as it stands in a message: its two sizes and its data.
func (b aBlock) wire() []byte { return block(b.original, b.data...) }

func (b aBlock) stored() bool { return len(b.data) == b.original }

// kind names the block's kind, and fails the test for a block that does not
// end as SSAS 2022 was seen to end one: ones in the unused bits of the last
// flag word, nothing after it, and four bytes of ones after a word that is
// used up.
func (b aBlock) kind(t *testing.T, what string) string {
	t.Helper()
	if b.stored() {
		return storedBlock
	}
	read, flags, unused, err := lastFlagWord(b.data, b.original)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	rest := b.data[read:]
	switch {
	case unused == 0 && !bytes.Equal(rest, []byte{0xff, 0xff, 0xff, 0xff}):
		t.Errorf("%s: the last flag word is used up and %x follows it, want ffffffff", what, rest)
	case unused > 0 && len(rest) != 0:
		t.Errorf("%s: %d bytes follow the last item: %x", what, len(rest), rest)
	case unused > 0 && flags&(1<<unused-1) != 1<<unused-1:
		t.Errorf("%s: the %d unused bits of the last flag word %#08x are not all ones", what, unused, flags)
	}
	return flagsLeft(unused)
}

// readAlike fails the test unless the block reads to the same bytes through
// the decompressor and through the second decoder.
func (b aBlock) readAlike(t *testing.T, what string) {
	t.Helper()
	got, err := xmla.Decompress(b.wire())
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if b.plain != nil && !bytes.Equal(got, b.plain) {
		t.Fatalf("%s: read alone it gives %d bytes, and in its message it gave %d", what, len(got), len(b.plain))
	}
	if len(got) != b.original {
		t.Fatalf("%s: %d bytes came of a block of %d", what, len(got), b.original)
	}
	if b.stored() {
		// The second decoder knows no stored block: the bytes are the data.
		if !bytes.Equal(got, b.data) {
			t.Fatalf("%s: a stored block was not read as its own bytes", what)
		}
		return
	}
	second, err := xpress.AppendDecompressed(nil, b.data)
	if err != nil {
		t.Fatalf("%s: the second decoder: %v", what, err)
	}
	if !bytes.Equal(got, second) {
		t.Fatalf("%s: %d bytes, and the second decoder gives %d; they first differ at byte %d", what, len(got), len(second), firstDifference(got, second))
	}
}

// blocksOf cuts a compressed message into its blocks.
func blocksOf(t *testing.T, message []byte) []aBlock {
	t.Helper()
	var all []aBlock
	for len(message) > 0 {
		if len(message) < 8 {
			t.Fatalf("%d bytes are left, short of a block's header", len(message))
		}
		original := int(binary.LittleEndian.Uint32(message))
		compressed := int(binary.LittleEndian.Uint32(message[4:]))
		if compressed > len(message)-8 {
			t.Fatalf("a block says %d bytes compressed and %d are left", compressed, len(message)-8)
		}
		all = append(all, aBlock{original: original, data: message[8 : 8+compressed]})
		message = message[8+compressed:]
	}
	return all
}

// cellAlphabet is the text of the one-cell statements: 62 characters of one
// byte and 34 of two, none twice, so that no part of it is a match and each
// character more is one or two items more in the reply's one block.
const cellAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789" +
	"αβγδεζηθικλμνξοπρστυφχψωабвгдежзик"

// noCompressText is text a block of which does not shrink: n characters
// drawn by a fixed seed from 20,000 of three bytes each.
func noCompressText(n int) string {
	r := rand.New(rand.NewPCG(582, 549))
	var b strings.Builder
	for range n {
		b.WriteRune(rune(0x4E00 + r.IntN(20000)))
	}
	return b.String()
}

// blockStatement is a statement whose reply's blocks are looked at.
type blockStatement struct {
	name, text string
	// cell is the text of the reply's one cell, for a statement of one row
	// and one cell.
	cell string
	// rows is how many rows the reply has.
	rows int
	// sampleOnly marks a statement that reads the sample database.
	sampleOnly bool
}

// cellOf is a statement of one row and one cell that holds the text. It
// reads nothing of a database.
func cellOf(mode xmlatest.ServerKind, cube, text string) string {
	if mode == xmlatest.Tabular {
		return `EVALUATE ROW("s", "` + text + `")`
	}
	return `WITH MEMBER [Measures].[s] AS "` + text + `" SELECT {[Measures].[s]} ON COLUMNS FROM [` + cube + `]`
}

const wideRows = 150_000

// blockStatements are the statements of a mode: a reply of one block for
// each length of the cell's text, a reply that holds blocks that do not
// shrink, and one of many full blocks.
func blockStatements(mode xmlatest.ServerKind, cube string) []blockStatement {
	var all []blockStatement
	letters := []rune(cellAlphabet)
	for n := 1; n <= len(letters); n++ {
		cell := string(letters[:n])
		all = append(all, blockStatement{name: fmt.Sprintf("cell-%02d", n), text: cellOf(mode, cube, cell), cell: cell, rows: 1})
	}
	noise := noCompressText(100_000)
	all = append(all, blockStatement{name: "no-compress", text: cellOf(mode, cube, noise), cell: noise, rows: 1})
	if mode == xmlatest.Tabular {
		return append(all, blockStatement{name: "wide", rows: wideRows, text: fmt.Sprintf(`EVALUATE SELECTCOLUMNS(GENERATESERIES(1, %d),
  "id", [Value],
  "name", "customer " & [Value],
  "city", SWITCH(MOD([Value], 5), 0, "Leeds", 1, "York", 2, "Hull", 3, "Ripon", "Wakefield"),
  "amount", CURRENCY([Value]) / 7,
  "ratio", [Value] / 3,
  "at", DATE(2020, 1, 1) + [Value] / 1440,
  "ok", MOD([Value], 2) = 0,
  "qty", MOD([Value] * 7919, 1000),
  "note", IF(MOD([Value], 10) = 0, BLANK(), "n" & MOD([Value] * 31, 977)),
  "total", [Value] * 1.25)
ORDER BY [id]`, wideRows)})
	}
	return append(all, blockStatement{name: "wide", rows: -1, sampleOnly: true, text: `SELECT {[Measures].[Internet Sales Amount], [Measures].[Internet Order Quantity]} ON COLUMNS,
  NON EMPTY [Customer].[Customer].[Customer].MEMBERS * [Product].[Subcategory].[Subcategory].MEMBERS ON ROWS
FROM [Adventure Works]`})
}

// blocksOfReplies sends each statement and returns the blocks of its reply,
// by the statement's name. It fails the test for a reply that did not come
// compressed, that is not cut into blocks as SSAS 2022 cuts one, whose rows
// are not the statement's, or of which a block is not read alike by the
// second decoder.
func blocksOfReplies(t *testing.T, cfg xmla.Config, statements []blockStatement) map[string][]aBlock {
	t.Helper()
	var (
		blocks []aBlock
		types  []string
	)
	xmla.SeeBlocks(t, func(b xmla.Block) {
		blocks = append(blocks, aBlock{original: b.Original, data: slices.Clone(b.Data), plain: slices.Clone(b.Plain)})
	})
	xmla.SeeReplies(t, func(_ *xmla.Conn, activity xmla.Activity, contentType string) {
		if activity == xmla.ActivityStatement {
			types = append(types, contentType)
		}
	})
	conn := openConfig(t, cfg)
	all := map[string][]aBlock{}
	for _, s := range statements {
		blocks, types = nil, nil
		rows, err := conn.Query(context.Background(), s.text)
		if err != nil {
			t.Fatalf("%s: Query: %v", s.name, err)
		}
		n := 0
		for rows.Next() {
			if n++; s.cell != "" {
				if got := rows.Row(); len(got) != 1 || got[0].Str != s.cell && got[0].Text != s.cell {
					t.Fatalf("%s: the row is %d cells and not the one cell asked for", s.name, len(got))
				}
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("%s: after %d rows: %v", s.name, n, err)
		}
		if s.rows >= 0 && n != s.rows {
			t.Fatalf("%s: %d rows, want %d", s.name, n, s.rows)
		}
		if len(types) != 1 || types[0] != xmlatest.ContentTypeCompressed {
			t.Fatalf("%s: the reply's TYPE is %q, want one reply of %s", s.name, types, xmlatest.ContentTypeCompressed)
		}
		kinds := map[string]int{}
		size, compressed := 0, 0
		for i, b := range blocks {
			what := fmt.Sprintf("%s, block %d of %d (%d bytes, %d compressed)", s.name, i+1, len(blocks), b.original, len(b.data))
			if b.original > xmlatest.SSASBlockBytes || i < len(blocks)-1 && b.original != xmlatest.SSASBlockBytes || b.original == 0 {
				t.Errorf("%s: every block but the last holds %d bytes, and the last what is left", what, xmlatest.SSASBlockBytes)
			}
			b.readAlike(t, what)
			kinds[b.kind(t, what)]++
			size, compressed = size+b.original, compressed+len(b.data)
		}
		if s.cell == "" || len(s.cell) > 300 {
			t.Logf("%s: %d rows, %d bytes in %d blocks of %d bytes compressed; stored %d, the extra word %d", s.name, n, size, len(blocks), compressed, kinds[storedBlock], kinds[flagsLeft(0)])
		}
		all[s.name] = blocks
	}
	return all
}

// blocksToRecord picks the block of each kind: for the kinds of a compressed
// block, the first of the one-cell replies that is one block of the kind, so
// that the block is a whole reply; for a stored block, the smallest there is.
func blocksToRecord(t *testing.T, statements []blockStatement, all map[string][]aBlock) map[string]aBlock {
	t.Helper()
	picked := map[string]aBlock{}
	for _, s := range statements {
		blocks := all[s.name]
		for _, b := range blocks {
			if old, ok := picked[storedBlock]; b.stored() && (!ok || b.original < old.original) {
				picked[storedBlock] = b
			}
		}
		if len(s.cell) > 300 || s.cell == "" || len(blocks) != 1 || blocks[0].stored() {
			continue
		}
		if kind := blocks[0].kind(t, s.name); picked[kind].data == nil {
			picked[kind] = blocks[0]
		}
	}
	return picked
}

// wantEveryKind fails the test for each kind of block that was not met.
func wantEveryKind(t *testing.T, picked map[string]aBlock) {
	t.Helper()
	var missing []string
	for _, kind := range blockKinds() {
		if picked[kind].data == nil {
			missing = append(missing, kind)
		}
	}
	if len(missing) > 0 {
		t.Errorf("no block of these kinds was met: %v", missing)
	}
}

// The recorded blocks are of every kind, each is what its name says, and
// each is read alike by the decompressor and by the second decoder. A
// compressed block is a whole reply of one cell.
func TestTheRecordedBlocksAreReadAlikeByASecondDecoder(t *testing.T) {
	checkRecordedBlocks(t, blocksDir)
}

// checkRecordedBlocks is the test of a folder of recorded blocks.
func checkRecordedBlocks(t *testing.T, blocksDir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(blocksDir, "*.block"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, strings.TrimSuffix(filepath.Base(f), ".block"))
	}
	want := blockKinds()
	sort.Strings(want)
	if !slices.Equal(names, want) {
		t.Fatalf("%s holds %q; the recorded blocks are %q, recorded by TestLiveTheCompressedBlocksAreRecorded under -update", blocksDir, names, want)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(blocksDir, name+".block"))
			if err != nil {
				t.Fatal(err)
			}
			blocks := blocksOf(t, raw)
			if len(blocks) != 1 {
				t.Fatalf("the file holds %d blocks, want 1", len(blocks))
			}
			b := blocks[0]
			b.readAlike(t, name)
			if got := b.kind(t, name); got != name {
				t.Fatalf("the block is of the kind %s", got)
			}
			plain, err := xmla.Decompress(raw)
			if err != nil {
				t.Fatal(err)
			}
			if why := notAFixture(string(plain), xmla.Config{}); why != "" {
				t.Errorf("the block holds %s", why)
			}
			if name == storedBlock {
				return
			}
			rows := readAll(t, mustQuery(t, string(plain)))
			if len(rows) != 1 || len(rows[0]) != 1 || rows[0][0].Str == "" || !strings.HasPrefix(cellAlphabet, rows[0][0].Str) {
				t.Errorf("the block is not a reply of one cell that holds the start of the alphabet: %v", rows)
			}
		})
	}
}

// oneCell is the reply the fake gives a one-cell statement.
func oneCell(text string) string {
	e := xmlatest.ElementName("[s]")
	return xmlatest.Rowset([]xmlatest.Field{{Name: "[s]", Type: "xsd:string"}}, "<"+e+">"+text+"</"+e+">")
}

// The fake's blocks are of every kind that is recorded from a server: the
// statements that record them, answered by the fake, meet each. This is the
// live test's own reading of blocks, run where there is no server.
func TestTheFakeServersBlocksAreOfEveryKind(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	statements := blockStatements(xmlatest.Tabular, tabularCube)
	statements = statements[:len(statements)-1] // but the wide one
	for _, s := range statements {
		srv.Reply(s.text, oneCell(s.cell))
	}
	all := blocksOfReplies(t, config(srv), statements)
	picked := blocksToRecord(t, statements, all)
	wantEveryKind(t, picked)

	// Recorded, the fake's blocks pass the test of the recorded ones, and
	// are then held to what the server sends.
	dir := t.TempDir()
	keepBlocks(t, dir, true, picked, config(srv))
	checkRecordedBlocks(t, dir)
	keepBlocks(t, dir, false, picked, config(srv))
}

// The blocks real SSAS sends are read alike by the second decoder, every one
// of every reply here, and are of every kind. Against the Tabular server the
// recorded blocks are what the server sends, byte for byte; with -update
// they are written from it instead.
func TestLiveTheCompressedBlocksAreRecorded(t *testing.T) {
	for _, mode := range xmlatest.ServerKinds {
		t.Run(string(mode), func(t *testing.T) {
			at := liveTarget(t, mode)
			var statements []blockStatement
			for _, s := range blockStatements(mode, at.cube) {
				if !s.sampleOnly || isSample(mode, at.cube) {
					statements = append(statements, s)
				}
			}
			all := blocksOfReplies(t, at.cfg, statements)
			picked := blocksToRecord(t, statements, all)
			// The recorded blocks are the Tabular server's: the statements
			// behind them read nothing of a database.
			if mode == xmlatest.Tabular {
				keepBlocks(t, blocksDir, *update, picked, at.cfg)
			}
			wantEveryKind(t, picked)
		})
	}
}

// keepBlocks holds the recorded blocks to what the server sent, or with
// -update writes them from it. A block that holds anything of a login is
// never written.
func keepBlocks(t *testing.T, blocksDir string, update bool, picked map[string]aBlock, cfg xmla.Config) {
	t.Helper()
	if update {
		if err := os.MkdirAll(blocksDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range blockKinds() {
		b, ok := picked[kind]
		if !ok {
			continue
		}
		if why := notAFixture(string(b.plain), cfg); why != "" {
			t.Fatalf("%s: the block holds %s and cannot be recorded", kind, why)
		}
		file := filepath.Join(blocksDir, kind+".block")
		if update {
			if err := os.WriteFile(file, b.wire(), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		recorded, err := os.ReadFile(file)
		if err != nil {
			t.Errorf("%s is not recorded: %v", kind, err)
			continue
		}
		if !bytes.Equal(recorded, b.wire()) {
			t.Errorf("%s is not what the server sends: %d bytes are recorded and the server's block is %d; they first differ at byte %d", file, len(recorded), len(b.wire()), firstDifference(recorded, b.wire()))
		}
	}
}
