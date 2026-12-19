package xmla

// The frame readers below the wire, where the bytes can be cut exactly.
//
// Ported from test/cpp/test_transport.cpp of druarnfield/xmla-extension,
// Apache-2.0, translated to Go, with the token-size cases of
// test/cpp/test_sealing.cpp.

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
)

// dimeChunks cuts data into records of at most size bytes, as a server may:
// only the first names a type and only the last sets ME.
func dimeChunks(data []byte, size int) []byte {
	var out []byte
	for first := true; first || len(data) > 0; first = false {
		n := min(len(data), size)
		record := appendDIMEMessage(nil, 0, data[:n])
		if !first {
			// Drop OPTIONS and TYPE with their lengths.
			record = append(record[:dimeHeaderLen:dimeHeaderLen], record[dimeHeaderLen+4+len(typeTextXML):]...)
			record[0] &^= 1 << 2
			record[1], record[3], record[7] = 0, 0, 0
		}
		data = data[n:]
		if len(data) > 0 {
			record[0] &^= 1 << 1
			record[0] |= 1
		}
		out = append(out, record...)
	}
	return out
}

func readMessage(r *bufio.Reader) ([]byte, error) {
	m, err := readDIMEMessage(r)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(m)
}

func TestMessagesOfManyRecordsReadInSmallPiecesArriveWhole(t *testing.T) {
	var first, second []byte
	for i := range 40_000 {
		first = append(first, byte('a'+i%23))
	}
	second = bytes.Repeat([]byte("xyz"), 1001)
	wire := append(dimeChunks(first, 1001), dimeChunks(second, 999)...)

	for name, r := range map[string]io.Reader{
		"a byte at a time":      iotest.OneByteReader(bytes.NewReader(wire)),
		"both in one segment":   bytes.NewReader(wire),
		"the error comes early": iotest.DataErrReader(bytes.NewReader(wire)),
	} {
		t.Run(name, func(t *testing.T) {
			br := bufio.NewReaderSize(r, 16)
			for i, want := range [][]byte{first, second} {
				got, err := readMessage(br)
				if err != nil {
					t.Fatalf("message %d: %v", i+1, err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("message %d did not arrive as it was sent", i+1)
				}
			}
			// A socket that closes where a reply is awaited is cut (spec
			// #123, section 7), even between messages.
			if _, err := readMessage(br); err != errCut {
				t.Errorf("after the last message: %v, want errCut", err)
			}
		})
	}
}

func TestAMessageCutAtAnyByteIsNeverAShortRead(t *testing.T) {
	wire := dimeChunks([]byte("<Envelope>twenty-odd</Envelope>"), 10)
	for cut := 1; cut < len(wire); cut++ {
		if _, err := readMessage(bufio.NewReader(bytes.NewReader(wire[:cut]))); err != errCut {
			t.Errorf("cut at %d of %d: %v, want errCut", cut, len(wire), err)
		}
	}
}

// The token size is the frame's to say: a mechanism other than NTLM has
// another.
func TestFramesReadAtEveryTokenSizeAndAcrossRecords(t *testing.T) {
	plain := bytes.Repeat([]byte("<row>payload</row>"), 30)
	for _, token := range []int{0, 16, 60, 64, 72} {
		sealed, err := appendSealed(nil, fakeSealer{maxChunk: 64, token: token}, plain)
		if err != nil {
			t.Fatal(err)
		}
		for _, record := range []int{1, 3, 128, len(sealed)} {
			m, err := readDIMEMessage(bufio.NewReader(bytes.NewReader(dimeChunks(sealed, record))))
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(&frameReader{r: m, s: fakeSealer{token: token}})
			if err != nil || !bytes.Equal(got, plain) {
				t.Errorf("tokens of %d, records of %d: read %d of %d bytes, %v", token, record, len(got), len(plain), err)
			}
		}
	}
}

// A socket that closes inside a frame is not the message ending inside it.
func TestASocketThatClosesInsideAFrameIsNotAResponseError(t *testing.T) {
	sealed, err := appendSealed(nil, fakeSealer{maxChunk: 8, token: 2}, []byte("abcdefgh"))
	if err != nil {
		t.Fatal(err)
	}
	wire := appendDIMEMessage(nil, 0, sealed)
	wire = wire[:len(wire)-dimePadding(len(sealed))]
	for cut := 1; cut < len(sealed); cut++ {
		m, err := readDIMEMessage(bufio.NewReader(bytes.NewReader(wire[:len(wire)-cut])))
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(&frameReader{r: m, s: fakeSealer{token: 2}})
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%d bytes short: %v, want io.ErrUnexpectedEOF", cut, err)
		}
	}
}
