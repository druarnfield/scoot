package ooxmlcrypt

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
	"time"
)

const testPassword = "correct horse"

var quickAgile = agileOptions{pkgHash: "SHA1", pwHash: "SHA512", pkgBits: 128, pwBits: 256, spins: 1000}

// splitFile returns the two streams of an encrypted file.
func splitFile(t testing.TB, file []byte) (info, pkg []byte) {
	t.Helper()
	c, err := openCompoundFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if info, err = c.stream("EncryptionInfo"); err != nil {
		t.Fatal(err)
	}
	if pkg, err = c.stream("EncryptedPackage"); err != nil {
		t.Fatal(err)
	}
	return info, pkg
}

func joinFile(info, pkg []byte) []byte {
	return buildCFB(512, namedStream{"EncryptedPackage", pkg}, namedStream{"EncryptionInfo", info})
}

// bounded runs Decrypt and fails the test if it takes long or allocates much
// more than the file's own size.
func bounded(t testing.TB, file []byte, password string) ([]byte, error) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	out, err := Decrypt(file, password)
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	if took > 10*time.Second {
		t.Errorf("took %v", took)
	}
	if got, limit := after.TotalAlloc-before.TotalAlloc, uint64(16*len(file)+1<<20); got > limit {
		t.Errorf("allocated %d bytes for a file of %d", got, len(file))
	}
	if err != nil && !errors.Is(err, ErrDamaged) && !errors.Is(err, ErrUnsupported) && !errors.Is(err, ErrWrongPassword) {
		t.Errorf("an error of no kind: %v", err)
	}
	return out, err
}

// Both schemes, cut at every 64th byte and a byte either side of it.
func TestTruncated(t *testing.T) {
	pkg := samplePackage(t, 10_000)
	for name, file := range map[string][]byte{
		"agile":    makeAgile(pkg, testPassword, quickAgile),
		"standard": makeStandard(pkg, testPassword, 128),
	} {
		var opened int
		for at := 0; at < len(file); at += 64 {
			for _, n := range []int{at - 1, at, at + 1} {
				if n < 0 {
					continue
				}
				out, err := bounded(t, file[:n], testPassword)
				if err == nil && bytes.Equal(out, pkg) {
					opened++ // only padding at the end of the last sector is lost
				} else if !errors.Is(err, ErrDamaged) {
					t.Errorf("%s cut to %d of %d bytes: %v", name, n, len(file), err)
				}
			}
		}
		t.Logf("%s: %d cuts lost only padding", name, opened)
	}
}

func TestTruncatedRealFile(t *testing.T) {
	file := readFile(t, featDir+"poifs-protected_sha512.xlsx")
	for _, c := range []struct {
		where string
		n     int
		says  string
	}{
		{"inside the signature", 5, "signature"},
		{"inside the header", 300, "header is cut short at 300"},
		{"after the header", 512, "room for only 0"},
		{"inside the first sector", 700, "FAT"},
		{"mid-stream", len(file) / 2, "compound file"},
		{"inside the last sector", len(file) - 200, ""},
	} {
		_, err := bounded(t, file[:c.n], "this is a test")
		t.Logf("%s: %v", c.where, err)
		if c.where == "inside the last sector" && err == nil {
			continue
		}
		wantError(t, err, ErrDamaged, c.says)
	}
}

func TestAgilePackageDamage(t *testing.T) {
	pkg := samplePackage(t, 10_000)
	info, stream := splitFile(t, makeAgile(pkg, testPassword, quickAgile))
	for _, at := range []int{0, 8, 9, 5000, len(stream) - 1} { // 0 is in the size field
		bad := bytes.Clone(stream)
		bad[at] ^= 0x20 // makes the size smaller, not impossible
		_, err := Decrypt(joinFile(info, bad), testPassword)
		wantError(t, err, ErrDamaged, "encrypted package is damaged")
	}
	_, err := Decrypt(joinFile(info, append(bytes.Clone(stream), make([]byte, 16)...)), testPassword)
	wantError(t, err, ErrDamaged, "encrypted package is damaged")
}

// Standard encryption has no integrity check. This holds what that means: the
// damage comes through as 16 wrong bytes, and only the zip can notice.
func TestStandardPackageDamage(t *testing.T) {
	pkg := samplePackage(t, 10_000)
	info, stream := splitFile(t, makeStandard(pkg, testPassword, 128))

	bad := bytes.Clone(stream)
	bad[8+5000] ^= 1
	got, err := Decrypt(joinFile(info, bad), testPassword)
	if err != nil {
		t.Fatalf("expected the damage to pass unnoticed, got %v", err)
	}
	for i := 0; i < len(pkg); i += 16 {
		same := bytes.Equal(got[i:min(i+16, len(pkg))], pkg[i:min(i+16, len(pkg))])
		if same == (i == 5000/16*16) {
			t.Errorf("block at %d: same = %v", i, same)
		}
	}
	zr, err := zip.NewReader(bytes.NewReader(got), int64(len(got)))
	if err != nil {
		t.Fatal(err)
	}
	r, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(io.Discard, r); !errors.Is(err, zip.ErrChecksum) {
		t.Errorf("reading the part gives %v, want a checksum error", err)
	}

	bad = bytes.Clone(stream)
	bad[8] ^= 1
	_, err = Decrypt(joinFile(info, bad), testPassword)
	wantError(t, err, ErrDamaged, "does not begin like a zip")

	// A size field that is too small cuts the zip's directory off its end.
	bad = append(sizeField(len(pkg)-100), stream[8:]...)
	if got, err = Decrypt(joinFile(info, bad), testPassword); err != nil {
		t.Fatal(err)
	}
	if _, err = zip.NewReader(bytes.NewReader(got), int64(len(got))); err == nil {
		t.Error("a zip without its end opens")
	}
}

// One flipped bit in each byte of EncryptionInfo: an error, or no effect.
func TestInfoDamage(t *testing.T) {
	pkg := samplePackage(t, 5_000)
	for name, file := range map[string][]byte{
		"agile":    makeAgile(pkg, testPassword, quickAgile),
		"standard": makeStandard(pkg, testPassword, 128),
	} {
		info, stream := splitFile(t, file)
		kinds := map[string]int{}
		for at := range info {
			bad := bytes.Clone(info)
			bad[at] ^= 1
			out, err := bounded(t, joinFile(bad, stream), testPassword)
			switch {
			case err == nil && bytes.Equal(out, pkg):
				kinds["no effect"]++
			case err == nil:
				t.Errorf("%s: byte %d flipped: decrypts to something else", name, at)
			case errors.Is(err, ErrDamaged):
				kinds["damaged"]++
			case errors.Is(err, ErrUnsupported):
				kinds["unsupported"]++
			default:
				kinds["wrong password"]++
			}
		}
		t.Logf("%s, %d bytes: %v", name, len(info), kinds)
	}
}

func put32(file []byte, off int, v uint32) []byte {
	b := bytes.Clone(file)
	binary.LittleEndian.PutUint32(b[off:], v)
	return b
}

// find returns where the directory entry of a stream is in a file built with
// 512-byte sectors.
func findEntry(t *testing.T, file []byte, name string) int {
	t.Helper()
	at := bytes.Index(file, utf16le(name+"\x00"))
	if at < 0 {
		t.Fatalf("no entry %s", name)
	}
	return at
}

func TestCompoundFileDamage(t *testing.T) {
	file := makeAgile(samplePackage(t, 10_000), testPassword, quickAgile)
	// buildCFB: the FAT is sector 0 (at 512) and EncryptedPackage starts at sector 1.
	pkgEntry, infoEntry := findEntry(t, file, "EncryptedPackage"), findEntry(t, file, "EncryptionInfo")
	rootEntry := findEntry(t, file, "Root Entry")
	miniFAT := (int(binary.LittleEndian.Uint32(file[60:])) + 1) * 512

	big := makeAgile(samplePackage(t, 8_000_000), testPassword, quickAgile)
	difat := int(binary.LittleEndian.Uint32(big[68:]))
	if difat >= sectEndOfChain {
		t.Fatal("the big file has no DIFAT")
	}
	if _, err := Decrypt(big, testPassword); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name string
		file []byte
		says string
	}{
		{"FAT chain loops", put32(file, 512+4*12, 5), "EncryptedPackage: FAT chain loops at sector 5"},
		{"FAT chain loops on itself", put32(file, 512+4*12, 12), "FAT chain loops at sector 12"},
		{"FAT chain ends early", put32(file, 512+4*12, sectEndOfChain), "FAT chain ends after 12 of 20 sectors"},
		{"FAT chain leaves the file", put32(file, 512+4*12, 9999), "FAT chain leads to sector 9999"},
		{"mini FAT chain loops", put32(file, miniFAT+4*3, 1), "EncryptionInfo: mini FAT chain loops at sector 1"},
		{"directory chain loops", put32(file, 512+4*int(binary.LittleEndian.Uint32(file[48:])), binary.LittleEndian.Uint32(file[48:])), "directory: FAT chain loops"},
		{"directory tree loops", put32(file, infoEntry+72, 1), "directory tree loops at entry 1"},
		{"directory entry absent", put32(file, infoEntry+72, 77), "directory entry 0x4d does not exist"},
		{"DIFAT loops or lies", put32(big, (difat+1)*512, 0xFFFFFF), "FAT sector 110"},
		{"DIFAT is not there", put32(big, 68, 0xFFFFFF), "the list of FAT sectors ends after 109"},
		{"huge FAT count", put32(file, 44, 0xFFFFFFFF), ""},
		{"no FAT", put32(file, 44, 0), "room for only 0"},
		{"huge stream", put32(file, pkgEntry+120, 0xFFFFFFFF), "EncryptedPackage claims 4294967295 bytes"},
		{"huge EncryptionInfo", put32(file, infoEntry+120, 0x7FFFFFFF), "EncryptionInfo: 2147483647 bytes long"},
		{"huge mini stream", put32(file, rootEntry+120, 0xFFFFFFF0), "mini stream claims"},
		{"empty package stream", put32(file, pkgEntry+120, 0), "its size field alone takes 8"},
		{"sector size", put32(file, 30, 31), "sector shift 31"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := bounded(t, c.file, testPassword)
			if c.says == "" {
				if err != nil || len(out) == 0 {
					t.Fatalf("a count that is too high does no harm, but: %v", err)
				}
				return
			}
			wantError(t, err, ErrDamaged, c.says)
		})
	}

	// A file of 4096-byte sectors has 64-bit stream sizes.
	o := quickAgile
	o.sectorSize = 4096
	v4 := makeAgile(samplePackage(t, 10_000), testPassword, o)
	_, err := bounded(t, put32(v4, findEntry(t, v4, "EncryptedPackage")+124, 0x80000000), testPassword)
	wantError(t, err, ErrDamaged, "EncryptedPackage claims 92233720368")

	// A DIFAT that loops: 4 sectors' worth of FAT numbers from one sector.
	loop := buildCFB(512, namedStream{"EncryptedPackage", make([]byte, 20_000_000)}, namedStream{"EncryptionInfo", make([]byte, 100)})
	d := int(binary.LittleEndian.Uint32(loop[68:]))
	_, err = bounded(t, put32(loop, (d+1)*512+508, uint32(d)), testPassword)
	wantError(t, err, ErrDamaged, "DIFAT chain loops at sector")
}

func TestPackageSizeField(t *testing.T) {
	info, stream := splitFile(t, makeAgile(samplePackage(t, 10_000), testPassword, quickAgile))
	for _, size := range []uint64{0, uint64(len(stream)-8) + 1, 1 << 40, 1 << 63, 1<<64 - 1} {
		bad := binary.LittleEndian.AppendUint64(nil, size)
		_, err := bounded(t, joinFile(info, append(bad, stream[8:]...)), testPassword)
		wantError(t, err, ErrDamaged, "the size field says")
	}
}

func TestAgileDescriptor(t *testing.T) {
	pkg := samplePackage(t, 5_000)
	for _, c := range []struct {
		name, old, new string
		kind           error
		says           string
	}{
		{"spin count over the limit", `spinCount="1000"`, `spinCount="10000001"`, ErrDamaged, "spinCount is 10000001"},
		{"spin count over 32 bits", `spinCount="1000"`, `spinCount="99999999999"`, ErrDamaged, "XML descriptor"},
		{"cipher", `cipherAlgorithm="AES"`, `cipherAlgorithm="3DES"`, ErrUnsupported, `"3DES"`},
		{"mode", `ChainingModeCBC`, `ChainingModeCFB`, ErrUnsupported, "ChainingModeCFB"},
		{"hash", `hashAlgorithm="SHA512"`, `hashAlgorithm="WHIRLPOOL"`, ErrUnsupported, "WHIRLPOOL"},
		{"key bits", `keyBits="128"`, `keyBits="4294967288"`, ErrDamaged, "no 4294967288-bit key"},
		{"hash size", `hashSize="64"`, `hashSize="65536"`, ErrDamaged, "hash size"},
		{"block size", `blockSize="16"`, `blockSize="4096"`, ErrDamaged, "block size"},
		{"salt size", `saltSize="16"`, `saltSize="17"`, ErrDamaged, "saltSize is 17"},
		{"no integrity check", `<dataIntegrity `, `<other `, ErrDamaged, "no dataIntegrity"},
		{"certificate only", `keyEncryptor/password">`, `keyEncryptor/certificate">`, ErrUnsupported, "keyEncryptor/certificate"},
		{"not closed", `</encryption>`, ``, ErrDamaged, "XML descriptor"},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := quickAgile
			o.edit = func(x string) string {
				if !strings.Contains(x, c.old) {
					t.Fatalf("%s is not in the descriptor", c.old)
				}
				return strings.ReplaceAll(x, c.old, c.new)
			}
			_, err := bounded(t, makeAgile(pkg, testPassword, o), testPassword)
			wantError(t, err, c.kind, c.says)
		})
	}
}

func TestOtherKindsOfFile(t *testing.T) {
	info, stream := splitFile(t, makeStandard(samplePackage(t, 5_000), testPassword, 128))
	version := func(major, minor byte) []byte {
		b := bytes.Clone(info)
		b[0], b[2] = major, minor
		return joinFile(b, stream)
	}
	salt := make([]byte, 16)
	rc4 := standardInfo(4, 0x6801, 0x8004, 128, salt, salt, make([]byte, 32))
	external := standardInfo(0x10, 0, 0, 0, salt, salt, make([]byte, 32))
	sha256 := standardInfo(0x24, 0x660E, 0x800C, 128, salt, salt, make([]byte, 32))
	for _, c := range []struct {
		name string
		file []byte
		kind error
		says string
	}{
		{"RC4", version(1, 1), ErrUnsupported, "RC4"},
		{"RC4 CryptoAPI", joinFile(rc4, stream), ErrUnsupported, "RC4 CryptoAPI"},
		{"external", joinFile(external, stream), ErrUnsupported, "third-party"},
		{"extensible", version(4, 3), ErrUnsupported, "extensible"},
		{"another hash", joinFile(sha256, stream), ErrUnsupported, "0x800c"},
		{"unknown version", version(9, 9), ErrUnsupported, "version 9.9"},
		{"old xls", buildCFB(512, namedStream{"Workbook", stream}), ErrUnsupported, ".xls"},
		{"rights management", buildCFB(512, namedStream{"EncryptedPackage", stream}, namedStream{"DRMEncryptedTransform", salt}), ErrUnsupported, "rights management"},
		{"no EncryptionInfo", buildCFB(512, namedStream{"EncryptedPackage", stream}), ErrDamaged, "no EncryptionInfo"},
		{"no EncryptedPackage", buildCFB(512, namedStream{"EncryptionInfo", info}), ErrDamaged, "no EncryptedPackage"},
		{"some compound file", buildCFB(512, namedStream{"WordDocument", stream}), ErrUnsupported, "not an encrypted workbook"},
		{"a plain zip", samplePackage(t, 1000), ErrDamaged, "signature"},
		{"nothing", nil, ErrDamaged, "signature"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := bounded(t, c.file, testPassword)
			wantError(t, err, c.kind, c.says)
		})
	}
}

func TestDamagedRealFiles(t *testing.T) {
	// POI's fuzzing found this one: the stream is longer than the file.
	_, err := bounded(t, readFile(t, wideDir+"poi/test-data/spreadsheet/crash-9bf3cd4bd6f50a8a9339d363c2c7af14b536865c.xlsx"), "")
	wantError(t, err, ErrDamaged, "claims 8872 bytes")
	// Written by ExtenXLS. The directory gives the stream 7848 bytes; its chain
	// holds 6144, which is all the package needs. msoffcrypto-tool refuses it too.
	_, err = bounded(t, readFile(t, wideDir+"poi/test-data/poifs/extenxls_pwd123.xlsx"), "pwd123")
	wantError(t, err, ErrDamaged, "FAT chain ends after 12 of 16 sectors")
}

// Thousands of damaged files, the same ones each time. Decrypt must return:
// an error of one of the three kinds or, for agile, the right package.
func TestMutated(t *testing.T) {
	pkg := samplePackage(t, 9_000)
	rng := rand.New(rand.NewPCG(381, 26))
	special := []uint32{0, 1, 2, 63, 64, 4095, 4096, 0x7FFFFFFF, 0x80000000, 0xFFFFFFFC, 0xFFFFFFFD, sectEndOfChain, sectFree}
	v4 := quickAgile
	v4.sectorSize = 4096
	for _, c := range []struct {
		name  string
		file  []byte
		n     int
		exact bool
	}{
		{"agile", makeAgile(pkg, testPassword, quickAgile), 3000, true},
		{"agile, 4096-byte sectors", makeAgile(pkg, testPassword, v4), 1000, true},
		{"standard", makeStandard(pkg, testPassword, 256), 500, false},
	} {
		kinds := map[error]int{}
		// The FAT, the directory and the mini stream are where a change bites:
		// half of the changes go there, not into the package.
		comp, err := openCompoundFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		pkgStart := (int(comp.entries["ENCRYPTEDPACKAGE"].start) + 1) * comp.ss
		pkgEnd := pkgStart + int(comp.entries["ENCRYPTEDPACKAGE"].size)
		place := func() int {
			for {
				p := rng.IntN(len(c.file))
				if p < pkgStart || p >= pkgEnd || rng.IntN(8) == 0 {
					return p
				}
			}
		}
		var slowest time.Duration
		for i := 0; i < c.n; i++ {
			b := bytes.Clone(c.file)
			for j := 0; j <= rng.IntN(4); j++ {
				p := place()
				switch rng.IntN(5) {
				case 0:
					b[p] ^= 1 << rng.IntN(8)
				case 1:
					b[p] = byte(rng.Uint32())
				case 2:
					binary.LittleEndian.PutUint32(b[min(p&^3, len(b)-4):], special[rng.IntN(len(special))])
				case 3:
					binary.LittleEndian.PutUint32(b[min(p&^3, len(b)-4):], rng.Uint32N(uint32(comp.nsect+2)))
				case 4:
					copy(b[p&^63:], b[place()&^63:][:64])
				}
			}
			if rng.IntN(20) == 0 {
				b = b[:rng.IntN(len(b))]
			}
			start := time.Now()
			out, err := bounded(t, b, testPassword)
			slowest = max(slowest, time.Since(start))
			if err == nil && c.exact && !bytes.Equal(out, pkg) {
				t.Errorf("%s, input %d: opened, with the wrong contents", c.name, i)
			}
			kinds[errors.Unwrap(err)]++
			if t.Failed() {
				return
			}
		}
		t.Logf("%s: %d inputs: %d damaged, %d unsupported, %d wrong password, %d opened; slowest %v",
			c.name, c.n, kinds[ErrDamaged], kinds[ErrUnsupported], kinds[ErrWrongPassword], kinds[nil], slowest)
	}
}
