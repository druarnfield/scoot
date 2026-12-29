package workbook

// encrypted_test.go: an encrypted workbook is opened with its password
// (ADR 0027). The two payroll workbooks were made outside this package, the
// standard one by excelize and the agile one by msoffcrypto-tool, and the
// hash each must decrypt to is what msoffcrypto-tool decrypts it to.

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	messyWorkbooks  = "../fileread/testdata/messy-workbooks/workbooks/"
	payrollPassword = "Harbour-Lane-26" // made up, as the generator's is
	payrollPackage  = "af3594fd7d8d81f87fd84beb4ecb4e62ddeb86d0fae1e8b413995743b73ec5f6"
	payrollRead     = `A1=text/General:"Payroll summary, October 2026. Confidential." | A3=text/General:"Emp no" B3=text/General:"Name" C3=text/General:"Pay date" D3=text/General:"Gross" E3=text/General:"Deductions" F3=text/General:"Net" | A4=text/General:"00417" B4=text/General:"A. Trevanion" C4=number/dd/mm/yyyy:"46325" D4=number/#,##0.00:"3120.4" E4=number/#,##0.00:"702.18" F4=number/#,##0.00:"2418.22" |`
)

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func payroll(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(messyWorkbooks + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAnEncryptedWorkbookOfEitherSchemeIsReadWithItsPassword(t *testing.T) {
	for _, name := range []string{"payroll-2026-10-protected.xlsx", "payroll-2026-10-protected-agile.xlsx"} {
		t.Run(name, func(t *testing.T) {
			data := payroll(t, name)
			before := sum(data)
			pkg, err := decrypt(data, payrollPassword)
			if err != nil {
				t.Fatal(err)
			}
			if got := sum(pkg); got != payrollPackage {
				t.Errorf("it decrypts to %d bytes of SHA-256 %s, want %s", len(pkg), got, payrollPackage)
			}
			if sum(data) != before {
				t.Error("decrypting changed the file's bytes")
			}
			got, err := readWith(name, data, Options{Password: payrollPassword})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(got, payrollRead) {
				t.Errorf("read\n  %s\nwant it to begin\n  %s", got, payrollRead)
			}
		})
	}
}

// The four failures of an encrypted workbook, each with its own sentence
// (spec section 11), and none of them holding a password.
func TestTheFourFailuresOfAnEncryptedWorkbookAreToldApart(t *testing.T) {
	const wrong = "Quay-Street-19" // made up
	pkg := pack(t, base(), packing{})
	agile := makeAgile(pkg, payrollPassword, quickAgile)
	info, stream := splitFile(t, agile)
	changed := bytes.Clone(stream)
	changed[len(changed)/2] ^= 0x20
	rc4 := bytes.Clone(info)
	rc4[0], rc4[2] = 1, 1
	for _, c := range []struct {
		name     string
		file     []byte
		password string
		is       error
		want     string
	}{
		{"no password declared", agile, "", ErrNoPassword,
			`the workbook "locked.xlsx": the workbook is encrypted, and no password is declared for it`},
		{"the declared password does not open it", agile, wrong, ErrWrongPassword,
			`the workbook "locked.xlsx": the workbook is encrypted, and the declared password does not open it`},
		{"the same of the standard scheme", makeStandard(pkg, payrollPassword, 128), wrong, ErrWrongPassword,
			`the workbook "locked.xlsx": the workbook is encrypted, and the declared password does not open it`},
		{"a scheme scoot does not read", joinFile(rc4, stream), payrollPassword, ErrScheme,
			`the workbook "locked.xlsx": the workbook is encrypted by a scheme scoot does not read: 40-bit RC4 encryption (EncryptionInfo version 1.1)`},
		{"a damaged file", joinFile(info, changed), payrollPassword, ErrDamaged,
			`the workbook "locked.xlsx": the encrypted workbook is damaged, in its EncryptedPackage stream: its bytes do not match the check (HMAC) stored with them`},
	} {
		_, err := readWith("locked.xlsx", c.file, Options{Password: c.password})
		if err == nil || err.Error() != c.want || !errors.Is(err, c.is) || !errors.Is(err, ErrEncrypted) {
			t.Errorf("%s failed with\n  %v\nwant\n  %s", c.name, err, c.want)
		}
		for _, other := range []error{ErrNoPassword, ErrWrongPassword, ErrScheme, ErrDamaged} {
			if other != c.is && errors.Is(err, other) {
				t.Errorf("%s is also %v", c.name, other)
			}
		}
		if err != nil && (strings.Contains(err.Error(), payrollPassword) || strings.Contains(err.Error(), wrong)) {
			t.Errorf("%s names a password: %v", c.name, err)
		}
	}
	if got, err := readWith("locked.xlsx", agile, Options{Password: payrollPassword}); err != nil || got != baseRead {
		t.Errorf("with its password it read\n  %s (%v)\nwant\n  %s", got, err, baseRead)
	}
}

// With no password declared, the fixed password under which Excel encrypts
// a workbook that opens without a prompt is tried.
func TestAWorkbookEncryptedUnderExcelsFixedPasswordOpensWithNoneDeclared(t *testing.T) {
	pkg := pack(t, base(), packing{})
	for name, file := range map[string][]byte{
		"agile": makeAgile(pkg, "VelvetSweatshop", quickAgile), "standard": makeStandard(pkg, "VelvetSweatshop", 128),
	} {
		if got, err := readWith("locked.xlsx", file, Options{}); err != nil || got != baseRead {
			t.Errorf("%s: read\n  %s (%v)\nwant\n  %s", name, got, err, baseRead)
		}
	}
}

// A password is declared for a whole file set: a workbook of it that is
// not encrypted is read as it is.
func TestAWorkbookThatIsNotEncryptedIsReadWhateverPasswordIsGiven(t *testing.T) {
	if got, err := readWith(madeUp, pack(t, base(), packing{}), Options{Password: payrollPassword}); err != nil || got != baseRead {
		t.Errorf("read\n  %s (%v)\nwant\n  %s", got, err, baseRead)
	}
}

// An encrypted workbook costs about twice its size in memory (ADR 0027):
// the file, and the workbook decrypted out of it. Nothing else of its size
// is allocated, in either scheme.
func TestDecryptingAllocatesAboutTwiceTheWorkbooksSize(t *testing.T) {
	pkg := samplePackage(t, 8<<20)
	for name, file := range map[string][]byte{
		"agile": makeAgile(pkg, testPassword, quickAgile), "standard": makeStandard(pkg, testPassword, 128),
	} {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		opened, err := unlocked(bytes.NewReader(file), int64(len(file)), testPassword, DefaultLimits.Encrypted)
		runtime.ReadMemStats(&after)
		if err != nil || !bytes.Equal(opened, pkg) {
			t.Fatalf("%s: %v", name, err)
		}
		got, most := after.TotalAlloc-before.TotalAlloc, uint64(len(file))*5/2
		if got > most {
			t.Errorf("%s: %d bytes were allocated for a file of %d, more than %d", name, got, len(file), most)
		}
		t.Logf("%s: a file of %d bytes, %d bytes allocated (%.2f times)", name, len(file), got, float64(got)/float64(len(file)))
	}
}

// An encrypted workbook is held in memory whole, so its file has a limit.
func TestAnEncryptedWorkbookOverItsLimitIsRefusedWithTheLimitAndTheSizeFound(t *testing.T) {
	file := makeAgile(pack(t, base(), packing{}), payrollPassword, quickAgile)
	_, err := readWith("locked.xlsx", file, Options{Password: payrollPassword, Limits: Limits{Encrypted: 1000}})
	want := fmt.Sprintf(`the workbook "locked.xlsx": the encrypted workbook is %d bytes, which is held in memory whole, over the limit of 1000`, len(file))
	if err == nil || err.Error() != want || !errors.Is(err, ErrOverLimit) {
		t.Errorf("failed with\n  %v\nwant\n  %s", err, want)
	}
	if DefaultLimits.Encrypted < 4*(100<<20) {
		t.Errorf("the limit of %d is not well above a workbook of 100 MB", DefaultLimits.Encrypted)
	}
}

// readWith is both for a workbook opened with options of its own.
func readWith(file string, data []byte, o Options) (string, error) {
	d1, e1 := readOpened(file, data, tokenizer{}, o)
	d2, e2 := readOpened(file, data, viaXML{}, o)
	if (e1 == nil) != (e2 == nil) || (e1 == nil && d1 != d2) {
		return "", errors.New("the two readings disagree:\n tokenizer:    " + d1 + " " + errText(e1) + "\n encoding/xml: " + d2 + " " + errText(e2))
	}
	return d1, e1
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// samplePackage is a small real zip, longer than one segment.
func samplePackage(t testing.TB, size int) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, err := w.CreateHeader(&zip.FileHeader{Name: "xl/workbook.xml", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(counting(8, size)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func wantError(t *testing.T, err, kind error, parts ...string) {
	t.Helper()
	if !errors.Is(err, kind) {
		t.Fatalf("got %v; want an error of the kind %q", err, kind)
	}
	for _, p := range parts {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("the message %q does not say %q", err, p)
		}
	}
}

// Every mix of hashes, with several key lengths, the two halves of the
// descriptor differing: Excel for Mac writes SHA1 for the workbook and
// SHA512 for the password.
func TestEveryMixOfHashesAndKeyLengthsOfBothSchemesIsDecrypted(t *testing.T) {
	pkg := samplePackage(t, 10_000)
	const pw = "Zürich-東京-😀" // made up
	check := func(name string, file []byte) {
		t.Run(name, func(t *testing.T) {
			got, err := decrypt(file, pw)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, pkg) {
				t.Error("not the package that was encrypted")
			}
			_, err = decrypt(file, "Zurich-東京-😀")
			wantError(t, err, ErrWrongPassword)
		})
	}
	for name, file := range madeFiles(pkg, pw) {
		check(name, file)
	}
}

func madeFiles(pkg []byte, pw string) map[string][]byte {
	m := map[string][]byte{}
	for _, bits := range []int{128, 192, 256} {
		m[fmt.Sprintf("standard-%d", bits)] = makeStandard(pkg, pw, bits)
	}
	hashes := []string{"SHA1", "SHA256", "SHA384", "SHA512"}
	for i, a := range hashes {
		for j, b := range hashes {
			o := agileOptions{pkgHash: a, pwHash: b, pkgBits: 128 + 64*((i+j)%3), pwBits: 128 + 64*(j%3), spins: 1000}
			m[fmt.Sprintf("agile-%s-%d-key-%s-%d", a, o.pkgBits, b, o.pwBits)] = makeAgile(pkg, pw, o)
		}
	}
	// A SHA-1 hash is shorter than an AES-256 key, which is then padded.
	m["agile-SHA1-256-key-SHA1-256"] = makeAgile(pkg, pw, agileOptions{pkgHash: "SHA1", pwHash: "SHA1", pkgBits: 256, pwBits: 256, spins: 1000})
	m["agile-4096-byte-sectors"] = makeAgile(pkg, pw, agileOptions{pkgHash: "SHA512", pwHash: "SHA512", pkgBits: 256, pwBits: 256, spins: 1000, sectorSize: 4096})
	m["agile-short-hmac-key"] = makeAgile(pkg, pw, agileOptions{pkgHash: "SHA512", pwHash: "SHA512", pkgBits: 256, pwBits: 256, spins: 1000, saltSizeHmacKey: true})
	return m
}

const testPassword = "correct horse" // made up

var quickAgile = agileOptions{pkgHash: "SHA1", pwHash: "SHA512", pkgBits: 128, pwBits: 256, spins: 1000}

// splitFile returns the two streams of an encrypted file.
func splitFile(t testing.TB, file []byte) (info, pkg []byte) {
	t.Helper()
	c, err := openCompoundFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if info, err = c.stream(streamInfo, inInfo); err != nil {
		t.Fatal(err)
	}
	if pkg, err = c.stream(streamWorkbook, inWorkbook); err != nil {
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
	out, err := decrypt(file, password)
	took := time.Since(start)
	runtime.ReadMemStats(&after)
	if took > 10*time.Second {
		t.Errorf("took %v", took)
	}
	if got, limit := after.TotalAlloc-before.TotalAlloc, uint64(16*len(file)+1<<20); got > limit {
		t.Errorf("allocated %d bytes for a file of %d", got, len(file))
	}
	if err != nil && !errors.Is(err, ErrDamaged) && !errors.Is(err, ErrScheme) && !errors.Is(err, ErrWrongPassword) && !errors.Is(err, ErrNotWorkbook) {
		t.Errorf("an error of no kind: %v", err)
	}
	return out, err
}

// Both schemes, cut at every 64th byte and a byte either side of it.
func TestAnEncryptedWorkbookCutShortIsDamagedOrLosesOnlyPadding(t *testing.T) {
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

func TestAChangedByteOfAnAgileWorkbookFailsItsCheckBeforeAnythingIsDecrypted(t *testing.T) {
	pkg := samplePackage(t, 10_000)
	info, stream := splitFile(t, makeAgile(pkg, testPassword, quickAgile))
	for _, at := range []int{0, 8, 9, 5000, len(stream) - 1} { // 0 is in the size field
		bad := bytes.Clone(stream)
		bad[at] ^= 0x20 // makes the size smaller, not impossible
		_, err := decrypt(joinFile(info, bad), testPassword)
		wantError(t, err, ErrDamaged, "in its EncryptedPackage stream: its bytes do not match the check (HMAC) stored with them")
	}
	_, err := decrypt(joinFile(info, append(bytes.Clone(stream), make([]byte, 16)...)), testPassword)
	wantError(t, err, ErrDamaged, "in its EncryptedPackage stream: its bytes do not match the check (HMAC) stored with them")
}

// Standard encryption has no integrity check. This holds what that means: the
// damage comes through as 16 wrong bytes, and only the zip can notice.
func TestAChangedByteOfAStandardWorkbookIsLeftToTheZipsChecksum(t *testing.T) {
	pkg := samplePackage(t, 10_000)
	info, stream := splitFile(t, makeStandard(pkg, testPassword, 128))

	bad := bytes.Clone(stream)
	bad[8+5000] ^= 1
	got, err := decrypt(joinFile(info, bad), testPassword)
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
	_, err = decrypt(joinFile(info, bad), testPassword)
	wantError(t, err, ErrDamaged, "does not begin as a zip file does")

	// A size field that is too small cuts the zip's directory off its end.
	bad = append(sizeField(len(pkg)-100), stream[8:]...)
	if got, err = decrypt(joinFile(info, bad), testPassword); err != nil {
		t.Fatal(err)
	}
	if _, err = zip.NewReader(bytes.NewReader(got), int64(len(got))); err == nil {
		t.Error("a zip without its end opens")
	}
}

// One flipped bit in each byte of EncryptionInfo: an error, or no effect.
func TestAFlippedBitOfEncryptionInfoFailsOrChangesNothing(t *testing.T) {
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
			case errors.Is(err, ErrScheme):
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

func TestADamagedCompoundFileFailsWithThePlace(t *testing.T) {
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
	if _, err := decrypt(big, testPassword); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name string
		file []byte
		says string
	}{
		{"FAT chain loops", put32(file, 512+4*12, 5), "in its EncryptedPackage stream: its FAT chain loops at sector 5"},
		{"FAT chain loops on itself", put32(file, 512+4*12, 12), "FAT chain loops at sector 12"},
		{"FAT chain ends early", put32(file, 512+4*12, sectEndOfChain), "FAT chain ends after 12 of 20 sectors"},
		{"FAT chain leaves the file", put32(file, 512+4*12, 9999), "FAT chain leads to sector 9999"},
		{"mini FAT chain loops", put32(file, miniFAT+4*3, 1), "in its EncryptionInfo stream: its mini FAT chain loops at sector 1"},
		{"directory chain loops", put32(file, 512+4*int(binary.LittleEndian.Uint32(file[48:])), binary.LittleEndian.Uint32(file[48:])), "in the compound file's directory: its FAT chain loops"},
		{"directory tree loops", put32(file, infoEntry+72, 1), "its tree loops at entry 1"},
		{"directory entry absent", put32(file, infoEntry+72, 77), "entry 0x4d does not exist"},
		{"DIFAT loops or lies", put32(big, (difat+1)*512, 0xFFFFFF), "FAT sector 110"},
		{"DIFAT is not there", put32(big, 68, 0xFFFFFF), "the list of FAT sectors ends after 109"},
		{"huge FAT count", put32(file, 44, 0xFFFFFFFF), ""},
		{"no FAT", put32(file, 44, 0), "room for only 0"},
		{"huge stream", put32(file, pkgEntry+120, 0xFFFFFFFF), "in its EncryptedPackage stream: it claims 4294967295 bytes"},
		{"huge EncryptionInfo", put32(file, infoEntry+120, 0x7FFFFFFF), "in its EncryptionInfo stream: it is 2147483647 bytes long"},
		{"huge mini stream", put32(file, rootEntry+120, 0xFFFFFFF0), "in the compound file's table of sectors: it claims"},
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
	wantError(t, err, ErrDamaged, "in its EncryptedPackage stream: it claims 92233720368")

	// A DIFAT that loops: 4 sectors' worth of FAT numbers from one sector.
	loop := buildCFB(512, namedStream{"EncryptedPackage", make([]byte, 20_000_000)}, namedStream{"EncryptionInfo", make([]byte, 100)})
	d := int(binary.LittleEndian.Uint32(loop[68:]))
	_, err = bounded(t, put32(loop, (d+1)*512+508, uint32(d)), testPassword)
	wantError(t, err, ErrDamaged, "DIFAT chain loops at sector")
}

func TestASizeFieldTheStreamHasNoRoomForIsDamage(t *testing.T) {
	info, stream := splitFile(t, makeAgile(samplePackage(t, 10_000), testPassword, quickAgile))
	for _, size := range []uint64{0, uint64(len(stream)-8) + 1, 1 << 40, 1 << 63, 1<<64 - 1} {
		bad := binary.LittleEndian.AppendUint64(nil, size)
		_, err := bounded(t, joinFile(info, append(bad, stream[8:]...)), testPassword)
		wantError(t, err, ErrDamaged, "its size field says")
	}
}

func TestAnAgileDescriptorScootCannotFollowIsDamagedOrAnotherScheme(t *testing.T) {
	pkg := samplePackage(t, 5_000)
	for _, c := range []struct {
		name, old, new string
		kind           error
		says           string
	}{
		{"spin count over the limit", `spinCount="1000"`, `spinCount="10000001"`, ErrDamaged, "spinCount is 10000001"},
		{"spin count over 32 bits", `spinCount="1000"`, `spinCount="99999999999"`, ErrDamaged, "XML descriptor"},
		{"cipher", `cipherAlgorithm="AES"`, `cipherAlgorithm="3DES"`, ErrScheme, `"3DES"`},
		{"mode", `ChainingModeCBC`, `ChainingModeCFB`, ErrScheme, "ChainingModeCFB"},
		{"hash", `hashAlgorithm="SHA512"`, `hashAlgorithm="WHIRLPOOL"`, ErrScheme, "WHIRLPOOL"},
		{"key bits", `keyBits="128"`, `keyBits="4294967288"`, ErrDamaged, "no 4294967288-bit key"},
		{"hash size", `hashSize="64"`, `hashSize="65536"`, ErrDamaged, "hash size"},
		{"block size", `blockSize="16"`, `blockSize="4096"`, ErrDamaged, "block size"},
		{"salt size", `saltSize="16"`, `saltSize="17"`, ErrDamaged, "saltSize is 17"},
		{"no integrity check", `<dataIntegrity `, `<other `, ErrDamaged, "no dataIntegrity"},
		{"certificate only", `keyEncryptor/password">`, `keyEncryptor/certificate">`, ErrScheme, "keyEncryptor/certificate"},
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

func TestASchemeScootDoesNotReadIsNamed(t *testing.T) {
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
		{"RC4", version(1, 1), ErrScheme, "RC4"},
		{"RC4 CryptoAPI", joinFile(rc4, stream), ErrScheme, "RC4 CryptoAPI"},
		{"external", joinFile(external, stream), ErrScheme, "a module of another maker"},
		{"extensible", version(4, 3), ErrScheme, "extensible"},
		{"another hash", joinFile(sha256, stream), ErrScheme, "0x800c"},
		{"unknown version", version(9, 9), ErrScheme, "version 9.9"},
		{"old xls", buildCFB(512, namedStream{"Workbook", stream}), ErrNotWorkbook, "it is an .xls workbook whatever its name ends in"},
		{"rights management", buildCFB(512, namedStream{"EncryptedPackage", stream}, namedStream{"DRMEncryptedTransform", salt}), ErrScheme, "rights management"},
		{"no EncryptionInfo", buildCFB(512, namedStream{"EncryptedPackage", stream}), ErrDamaged, "no EncryptionInfo"},
		{"no EncryptedPackage", buildCFB(512, namedStream{"EncryptionInfo", info}), ErrDamaged, "no EncryptedPackage"},
		{"some compound file", buildCFB(512, namedStream{"WordDocument", stream}), ErrNotWorkbook, "a compound file that holds no encrypted workbook"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := bounded(t, c.file, testPassword)
			wantError(t, err, c.kind, c.says)
		})
	}
}

// Thousands of damaged files, the same ones each time. Each fails as one
// of the kinds or, for agile, opens as the workbook that was encrypted.
func TestAnEncryptedWorkbookChangedAtRandomNeverOpensWrong(t *testing.T) {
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
		{"agile", makeAgile(pkg, testPassword, quickAgile), 1500, true},
		{"agile, 4096-byte sectors", makeAgile(pkg, testPassword, v4), 500, true},
		{"standard", makeStandard(pkg, testPassword, 256), 200, false},
	} {
		kinds := map[error]int{}
		// The FAT, the directory and the mini stream are where a change bites:
		// half of the changes go there, not into the package.
		comp, err := openCompoundFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		pkgStart := (int(comp.entries[upper(streamWorkbook)].start) + 1) * comp.ss
		pkgEnd := pkgStart + int(comp.entries[upper(streamWorkbook)].size)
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
			for _, kind := range []error{ErrDamaged, ErrScheme, ErrWrongPassword, ErrNotWorkbook} {
				if errors.Is(err, kind) {
					kinds[kind]++
				}
			}
			if err == nil {
				kinds[nil]++
			}
			if t.Failed() {
				return
			}
		}
		t.Logf("%s: %d inputs: %d damaged, %d of another scheme, %d wrong password, %d no workbook, %d opened; slowest %v",
			c.name, c.n, kinds[ErrDamaged], kinds[ErrScheme], kinds[ErrWrongPassword], kinds[ErrNotWorkbook], kinds[nil], slowest)
	}
}
