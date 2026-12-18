package main

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"unicode/utf16"

	"github.com/oiweiwei/go-msrpc/ssp/crypto"
	"github.com/oiweiwei/go-msrpc/ssp/ntlm"
)

func main() {
	ctx := context.Background()
	key, _ := hex.DecodeString("55555555555555555555555555555555")
	signKey, _ := crypto.MD5(key, []byte("session key to client-to-server signing key magic constant\x00"))
	sealKey, _ := crypto.MD5(key, []byte("session key to client-to-server sealing key magic constant\x00"))
	fmt.Println("signKey", hex.EncodeToString(signKey), "want 4788dc861b4782f35d43fd98fe1a2d39")
	fmt.Println("sealKey", hex.EncodeToString(sealKey), "want 59f600973cc4960a25480a7c196e4c58")
	c, _ := ntlm.NewCipher(ctx, sealKey, ntlm.HMACMD5(signKey))
	u := utf16.Encode([]rune("Plaintext"))
	msg := make([]byte, 2*len(u))
	for i, r := range u {
		binary.LittleEndian.PutUint16(msg[2*i:], r)
	}
	// same order as Mechanism.Wrap: checksum over plaintext, encrypt, then RC4 the checksum
	chk, _ := c.Checksum(0, msg)
	c.XORKeyStream(msg)
	c.XORKeyStream(chk)
	sig := append([]byte{1, 0, 0, 0}, chk...)
	sig = append(sig, 0, 0, 0, 0)
	fmt.Println("sealed", hex.EncodeToString(msg), "want 54e50165bf1936dc996020c1811b0f06fb5f")
	fmt.Println("sig   ", hex.EncodeToString(sig), "want 010000007fb38ec5c55d497600000000")
}
