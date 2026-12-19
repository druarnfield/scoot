// PROTOTYPE, throwaway, for the failure-classification question on map #96. NTLM sealing and DIME
// framing copied unchanged from spikes/xmla-multidimensional (itself ported from
// druarnfield/xmla-extension, Apache-2.0). See FINDINGS.md.
package main

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rc4"
	"encoding/binary"
	"fmt"
	"io"
)

// ---- NTLM session security: NTLMv2 + ESS + KEY_EXCH + 128, connection-oriented ([MS-NLMP] 3.4) ----

type dir struct {
	signKey []byte
	rc4     *rc4.Cipher
	seq     uint32
}

func derive(key []byte, magic string) []byte {
	h := md5.New()
	h.Write(key)
	h.Write([]byte(magic + "\x00"))
	return h.Sum(nil)
}

func newDir(sessionKey []byte, side string) *dir {
	c, _ := rc4.NewCipher(derive(sessionKey, "session key to "+side+" sealing key magic constant"))
	return &dir{signKey: derive(sessionKey, "session key to "+side+" signing key magic constant"), rc4: c}
}

func (d *dir) mac(plain []byte) []byte {
	sig := make([]byte, 16)
	binary.LittleEndian.PutUint32(sig[0:], 1)
	binary.LittleEndian.PutUint32(sig[12:], d.seq)
	h := hmac.New(md5.New, d.signKey)
	h.Write(sig[12:16])
	h.Write(plain)
	d.rc4.XORKeyStream(sig[4:12], h.Sum(nil)[:8])
	d.seq++
	return sig
}

func (d *dir) seal(plain []byte) (ct, sig []byte) {
	ct = make([]byte, len(plain))
	d.rc4.XORKeyStream(ct, plain)
	return ct, d.mac(plain)
}

func (d *dir) unseal(ct, sig []byte) ([]byte, error) {
	plain := make([]byte, len(ct))
	d.rc4.XORKeyStream(plain, ct)
	want := d.mac(plain)
	if !hmac.Equal(want, sig) {
		return nil, fmt.Errorf("bad signature: got %x want %x", sig, want)
	}
	return plain, nil
}

// ---- DIME ([MS-SSAS] 2.1.1) ----

type record struct {
	mb, me, cf bool
	typeT      byte
	options    []byte
	id         []byte
	typ        string
	data       []byte
}

func pad(n int) int { return (4 - n%4) % 4 }

func encodeRecord(options []byte, data []byte) []byte {
	typ := "text/xml"
	out := []byte{1<<3 | 1<<2 | 1<<1, 1 << 4}
	out = binary.BigEndian.AppendUint16(out, uint16(len(options)))
	out = binary.BigEndian.AppendUint16(out, 0)
	out = binary.BigEndian.AppendUint16(out, uint16(len(typ)))
	out = binary.BigEndian.AppendUint32(out, uint32(len(data)))
	for _, f := range [][]byte{options, nil, []byte(typ), data} {
		out = append(out, f...)
		out = append(out, make([]byte, pad(len(f)))...)
	}
	return out
}

func readRecord(r io.Reader) (record, error) {
	var h [12]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return record{}, fmt.Errorf("reading DIME header: %w", err)
	}
	if h[0]>>3 != 1 {
		return record{}, fmt.Errorf("DIME version %d, header % x", h[0]>>3, h)
	}
	rec := record{mb: h[0]&4 != 0, me: h[0]&2 != 0, cf: h[0]&1 != 0, typeT: h[1] >> 4}
	lens := []int{int(binary.BigEndian.Uint16(h[2:])), int(binary.BigEndian.Uint16(h[4:])),
		int(binary.BigEndian.Uint16(h[6:])), int(binary.BigEndian.Uint32(h[8:]))}
	fields := make([][]byte, 4)
	for i, n := range lens {
		b := make([]byte, n+pad(n))
		if _, err := io.ReadFull(r, b); err != nil {
			return record{}, fmt.Errorf("reading DIME field %d (%d bytes): %w", i, n, err)
		}
		fields[i] = b[:n]
	}
	rec.options, rec.id, rec.typ, rec.data = fields[0], fields[1], string(fields[2]), fields[3]
	return rec, nil
}

func (r record) String() string {
	return fmt.Sprintf("MB=%v ME=%v CF=%v TYPE_T=%d options=%x id=%x type=%q data=%d",
		r.mb, r.me, r.cf, r.typeT, r.options, r.id, r.typ, len(r.data))
}
