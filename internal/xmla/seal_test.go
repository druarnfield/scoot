package xmla

// The seal and the sealed frame, tested below the wire: the vectors
// [MS-NLMP] publishes, and the refusals no server can be made to provoke.

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
)

// The values of [MS-NLMP] 4.2.4 (NTLMv2 authentication): the session key of
// 4.2.1 after the key exchange of 4.2.4.2.3, and the flags of the CHALLENGE
// message in 4.2.4.3.
var (
	vectorSessionKey = bytes.Repeat([]byte{0x55}, 16)
	// "Plaintext" in UTF-16LE, the message of 4.2.4.4.
	vectorPlain = []byte("P\x00l\x00a\x00i\x00n\x00t\x00e\x00x\x00t\x00")
)

const (
	vectorFlags = 0xE28A8233
	// 4.2.4.4, GSS_WrapEx: the sealed message and its signature, with a
	// sequence number of 0.
	vectorData  = "54e50165bf1936dc996020c1811b0f06fb5f"
	vectorToken = "010000007fb38ec5c55d497600000000"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTheSealPassesTheSpecsTestVector(t *testing.T) {
	client, err := newNTLMSealer(vectorSessionKey, vectorFlags, true)
	if err != nil {
		t.Fatal(err)
	}

	data, token, err := client.Seal(vectorPlain)
	if err != nil {
		t.Fatal(err)
	}

	if want := unhex(t, vectorData); !bytes.Equal(data, want) {
		t.Errorf("sealed data\n got %x\nwant %x", data, want)
	}
	if want := unhex(t, vectorToken); !bytes.Equal(token, want) {
		t.Errorf("token\n got %x\nwant %x", token, want)
	}
}

func TestTheSealUnsealsTheSpecsTestVector(t *testing.T) {
	// The vector is a client's message, so the reader is the server's side.
	server, err := newNTLMSealer(vectorSessionKey, vectorFlags, false)
	if err != nil {
		t.Fatal(err)
	}

	plain, err := server.Unseal(unhex(t, vectorData), unhex(t, vectorToken))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plain, vectorPlain) {
		t.Errorf("unsealed %x, want %x", plain, vectorPlain)
	}
}

func TestTheSealKeepsOneSequenceNumberPerDirection(t *testing.T) {
	client, _ := newNTLMSealer(vectorSessionKey, vectorFlags, true)
	server, _ := newNTLMSealer(vectorSessionKey, vectorFlags, false)

	var frames [][2][]byte
	for _, msg := range []string{"first", "second", "third"} {
		data, token, err := client.Seal([]byte(msg))
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, [2][]byte{data, token})
	}
	// The sequence number is the token's last four bytes ([MS-NLMP] 2.2.2.9.2).
	for i, f := range frames {
		if got := f[1][12]; int(got) != i {
			t.Errorf("frame %d carries sequence number %d", i, got)
		}
	}

	if _, err := server.Unseal(frames[0][0], frames[0][1]); err != nil {
		t.Fatalf("the first frame: %v", err)
	}
	// The third frame where the second is due: out of sequence.
	if _, err := server.Unseal(frames[2][0], frames[2][1]); err == nil {
		t.Error("a frame out of sequence unsealed")
	}
}

func TestTheSealRefusesAContextWithoutConfidentiality(t *testing.T) {
	cases := map[string]uint32{
		"signing only":                 vectorFlags &^ ntlmSeal,
		"no signing":                   vectorFlags &^ ntlmSign,
		"no extended session security": vectorFlags &^ ntlmExtendedSessionSecurity,
	}
	for name, flags := range cases {
		t.Run(name, func(t *testing.T) {
			if s, err := newNTLMSealer(vectorSessionKey, flags, true); err == nil {
				t.Errorf("got a sealer (%T) for a context with flags %#x", s, flags)
			}
		})
	}
}

// fakeSealer stands in for a mechanism the client has not met: it is how the
// frame code is shown to assume nothing about NTLM.
type fakeSealer struct {
	maxChunk int
	token    int // token bytes per frame
	grow     int // bytes added to the data: a mechanism that pads
}

func (f fakeSealer) Seal(plain []byte) (data, token []byte, err error) {
	data = append(bytes.ToUpper(plain), make([]byte, f.grow)...)
	return data, bytes.Repeat([]byte{'t'}, f.token), nil
}

func (f fakeSealer) Unseal(data, token []byte) ([]byte, error) {
	if !bytes.Equal(token, bytes.Repeat([]byte{'t'}, f.token)) {
		return nil, errors.New("bad token")
	}
	return bytes.ToLower(data), nil
}

func (f fakeSealer) MaxChunk() int { return f.maxChunk }

func TestASealedFrameIsLaidOutAsTheSpecSays(t *testing.T) {
	// [MS-SSAS] 2.1.3: DATA_SIZE, TOKEN_SIZE, DATA, TOKEN; sizes little-endian.
	got, err := appendSealed(nil, fakeSealer{maxChunk: 3, token: 2}, []byte("abcde"))
	if err != nil {
		t.Fatal(err)
	}
	want := "\x03\x00\x02\x00ABCtt" + "\x02\x00\x02\x00DEtt"
	if string(got) != want {
		t.Errorf("frames\n got %q\nwant %q", got, want)
	}
}

func TestOversizeFramesAreRefused(t *testing.T) {
	cases := map[string]fakeSealer{
		"a chunk size past the 16-bit field": {maxChunk: 0x10000, token: 16},
		"a token past the 16-bit field":      {maxChunk: 100, token: 0x10000},
		"data grown past the 16-bit field":   {maxChunk: 0xFFFF, token: 16, grow: 1},
		"a mechanism that pads":              {maxChunk: 100, token: 16, grow: 8},
		"no chunk size":                      {maxChunk: 0, token: 16},
	}
	for name, s := range cases {
		t.Run(name, func(t *testing.T) {
			out, err := appendSealed(nil, s, bytes.Repeat([]byte{'x'}, 0x10000))
			if err == nil {
				t.Errorf("sealed %d bytes without complaint", len(out))
			}
		})
	}
}

func TestTheLargestFrameThatFitsIsSent(t *testing.T) {
	plain := bytes.Repeat([]byte{'x'}, 0xFFFF)
	out, err := appendSealed(nil, fakeSealer{maxChunk: 0xFFFF, token: 0xFFFF}, plain)
	if err != nil {
		t.Fatal(err)
	}
	back, err := io.ReadAll(&frameReader{r: bytes.NewReader(out), s: fakeSealer{token: 0xFFFF}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(back, plain) {
		t.Error("the frame did not read back as sent")
	}
}

func TestAMessageThatEndsInsideAFrameIsAResponseError(t *testing.T) {
	whole, err := appendSealed(nil, fakeSealer{maxChunk: 4, token: 2}, []byte("abcdefgh"))
	if err != nil {
		t.Fatal(err)
	}
	// Every cut but the one between the two frames, which is a whole frame
	// followed by the end of the message.
	for cut := 1; cut < len(whole); cut++ {
		if cut == len(whole)/2 {
			continue
		}
		_, err := io.ReadAll(&frameReader{r: bytes.NewReader(whole[:cut]), s: fakeSealer{token: 2}})
		var xe *Error
		if !errors.As(err, &xe) || xe.Kind != Response {
			t.Errorf("cut at %d of %d: got %v, want a Response error", cut, len(whole), err)
		}
	}
}

func TestAnErrorFromBelowTheFramesIsPassedOn(t *testing.T) {
	whole, _ := appendSealed(nil, fakeSealer{maxChunk: 4, token: 2}, []byte("abcd"))
	broken := errors.New("socket reset")
	r := io.MultiReader(bytes.NewReader(whole[:5]), errReader{broken})

	_, err := io.ReadAll(&frameReader{r: r, s: fakeSealer{token: 2}})
	if err != broken {
		t.Errorf("got %v, want the error from below unchanged", err)
	}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

func TestTheBase64DecoderAcceptsATokenWrappedAt76Characters(t *testing.T) {
	// 100 bytes encode to 136 characters: two lines as SSAS breaks them.
	token := bytes.Repeat([]byte{0xA5, 0x00, 0xFF, 0x3C}, 25)
	const encoded = "pQD/PKUA/zylAP88pQD/PKUA/zylAP88pQD/PKUA/zylAP88pQD/PKUA/zylAP88pQD/PKUA/zyl \r\n" +
		"AP88pQD/PKUA/zylAP88pQD/PKUA/zylAP88pQD/PKUA/zylAP88pQD/PA=="
	if first, _, _ := strings.Cut(encoded, " "); len(first) != 76 {
		t.Fatalf("the first line is %d characters, not 76", len(first))
	}

	got, err := decodeBase64(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, token) {
		t.Errorf("decoded %x, want %x", got, token)
	}
}
