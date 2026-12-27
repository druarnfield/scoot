package ooxmlcrypt

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Where the test workbooks are. They are never committed: the messy ones
// are on branch prototype/messy-workbooks, the public ones are fetched as
// the real files research says. A test whose file is absent is skipped.
var (
	messyDir = dirFrom("SCOOT_MESSY_WORKBOOKS", "dev/scoot-messy-workbooks/prototypes/messy-workbooks/workbooks/")
	featDir  = dirFrom("SCOOT_REAL_EXCEL_FILES", "real-excel-files/") + "features/"
	wideDir  = dirFrom("SCOOT_REAL_EXCEL_FILES_WIDE", "real-excel-files-wide/")
)

func dirFrom(env, underHome string) string {
	if d := os.Getenv(env); d != "" {
		return strings.TrimRight(d, "/") + "/"
	}
	home, _ := os.UserHomeDir()
	return home + "/" + underHome
}

// realFiles are workbooks this package did not make. want is the SHA-256 of
// what msoffcrypto-tool decrypts the file to, except where noted.
var realFiles = []struct {
	path, password, want string
}{
	{messyDir + "payroll-2026-10-protected.xlsx", "Harbour-Lane-26", "af3594fd7d8d81f87fd84beb4ecb4e62ddeb86d0fae1e8b413995743b73ec5f6"},
	{messyDir + "payroll-2026-10-protected-agile.xlsx", "Harbour-Lane-26", "af3594fd7d8d81f87fd84beb4ecb4e62ddeb86d0fae1e8b413995743b73ec5f6"},
	{featDir + "poi-protected_passtika.xlsx", "tika", "2bf260af678ac1b93b5dc618e0892aff98062f4566b3b6f5f3c9cba4e02b8d68"},
	{featDir + "poifs-60320-protected.xlsx", "Test001!!", "8ef5a3932a63ce7065114e38563535651d83bd398888a94bbce208f30ef26afc"},
	{featDir + "poifs-protected_sha512.xlsx", "this is a test", "57e6892ba449ce51749df42210b396435000a2fea8215314912219e015318775"},
	{wideDir + "poi/test-data/poifs/protect.xlsx", "", "d0cb0996f2dad255e9fe914675419286f049cbd933dd70f51074ed4f32aba42e"},
	{wideDir + "poi/test-data/spreadsheet/58616.xlsx", "", "2f5bc342ad84b8c49f53f1417d541f336cdf398e49c7d6725602108573cf560b"},
	{wideDir + "calamine/tests/password_protected.xlsx", "123", "1369c02282c71bfed9838fe7637949493147b4367b859c7fecd8926a9b020cb2"},
	{wideDir + "excelize/test/encryptAES.xlsx", "password", "64e39807e7868623d3e1d7fe1ceb9bd819bff6fa28c37b843d1af5a5933e9921"},
	{wideDir + "excelize/test/encryptSHA1.xlsx", "password", "69179d567537d225a8ffbcb1785a46a7d316089c2263eebc4d329b62d71dcf26"},
	{wideDir + "excelize/test/encryptSHA512.xlsx", "password", "8e45a2d3ad2d1d408fd7b8d764cfe5264dc55c1cd79c81f2041cd96d5a936f8d"},
}

func readFile(t testing.TB, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("test file absent: %v", err)
	}
	return b
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func base(path string) string { return path[strings.LastIndex(path, "/")+1:] }

// samplePackage is a small real zip, longer than one segment.
func samplePackage(t testing.TB, size int) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, err := w.CreateHeader(&zip.FileHeader{Name: "xl/workbook.xml", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	f.Write(counting(8, size))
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

func TestIsCFB(t *testing.T) {
	if !IsCFB(cfbMagic[:]) || !IsCFB(append(cfbMagic[:], 1, 2)) {
		t.Error("a compound file is not recognised")
	}
	if IsCFB(nil) || IsCFB(cfbMagic[:7]) || IsCFB([]byte("PK\x03\x04xxxxxx")) {
		t.Error("something else is taken for a compound file")
	}
}

func TestRealFiles(t *testing.T) {
	for _, f := range realFiles {
		t.Run(base(f.path), func(t *testing.T) {
			file := readFile(t, f.path)
			before := sum(file)
			got, err := Decrypt(file, f.password)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(got, []byte("PK")) || sum(got) != f.want {
				t.Errorf("decrypts to %d bytes, SHA-256 %s; msoffcrypto-tool gives %s", len(got), sum(got), f.want)
			}
			if sum(file) != before {
				t.Error("Decrypt changed its input")
			}
			zr, err := zip.NewReader(bytes.NewReader(got), int64(len(got)))
			if err != nil || len(zr.File) == 0 {
				t.Errorf("not a readable zip: %v", err)
			}

			_, err = Decrypt(file, "not the password")
			wantError(t, err, ErrWrongPassword, "does not open it")
			if f.password != "" {
				_, err = Decrypt(file, "")
				wantError(t, err, ErrWrongPassword, "password-protected", "no password was declared")
				_, err = Decrypt(file, strings.ToUpper(f.password)+" ")
				wantError(t, err, ErrWrongPassword)
			}
		})
	}
}

// Every mix of hashes, with several key lengths, the two halves of the
// descriptor differing. msoffcrypto-tool 6.1.2 decrypts these same files to the
// same package, but for those with a 192-bit package key or SHA-1 with a 256-bit
// password key. There it neither cuts the key to keyBits nor pads the hash with
// 0x36, as the published text says to; with those two corrected, it agrees.
func TestMade(t *testing.T) {
	pkg := samplePackage(t, 10_000)
	const pw = "Zürich-東京-😀"
	check := func(name string, file []byte) {
		t.Run(name, func(t *testing.T) {
			got, err := Decrypt(file, pw)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, pkg) {
				t.Error("not the package that was encrypted")
			}
			_, err = Decrypt(file, "Zurich-東京-😀")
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

// Decrypts the file named in OOXMLCRYPT_BIG; for measuring.
func BenchmarkBig(b *testing.B) {
	path := os.Getenv("OOXMLCRYPT_BIG")
	if path == "" {
		b.Skip("OOXMLCRYPT_BIG is not set")
	}
	file := readFile(b, path)
	b.SetBytes(int64(len(file)))
	for b.Loop() {
		if _, err := Decrypt(file, os.Getenv("OOXMLCRYPT_BIG_PASSWORD")); err != nil {
			b.Fatal(err)
		}
	}
}
