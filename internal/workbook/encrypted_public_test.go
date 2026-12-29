package workbook

// encrypted_public_test.go: the real encrypted workbooks of proof/files.tsv,
// which are fetched against their checksums and never committed (ADR 0027).
// Each must decrypt to the hash stored beside it, which is the hash of what
// msoffcrypto-tool, another implementation, decrypts it to. It runs outside
// the pull-request suite, by scripts/workbook-proof.sh.

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// encryptedPublic is one line of proof/files.tsv that gives decrypts_to.
type encryptedPublic struct{ name, sha256, password, decryptsTo string }

func encryptedPublicWorkbooks(t *testing.T) (out []encryptedPublic) {
	t.Helper()
	f, err := os.Open("proof/files.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		line := lines.Text()
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		// name, sha256, bytes, licence, password, decrypts_to, source, url
		p := strings.Split(line, "\t")
		if len(p) != 8 {
			t.Fatalf("proof/files.tsv: a line of %d fields, want 8: %s", len(p), line)
		}
		if p[5] != "" {
			out = append(out, encryptedPublic{name: p[0], sha256: p[1], password: p[4], decryptsTo: p[5]})
		} else if p[4] != "" {
			t.Errorf("proof/files.tsv: %s has a password and no hash to decrypt to", p[0])
		}
	}
	if err := lines.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// The list is checked in the pull-request suite, where the files are not.
func TestTheProofListsRealEncryptedWorkbooksOfBothSchemesWithTheirHashes(t *testing.T) {
	listed := encryptedPublicWorkbooks(t)
	if len(listed) < 9 {
		t.Errorf("%d encrypted workbooks are listed, want the 9 of ADR 0027's prototype or more", len(listed))
	}
	promptless := 0
	for _, w := range listed {
		if len(w.decryptsTo) != 64 || len(w.sha256) != 64 {
			t.Errorf("%s: a hash that is no SHA-256", w.name)
		}
		if w.password == "" {
			promptless++
		}
	}
	if promptless == 0 {
		t.Error("no listed workbook opens under Excel's fixed password")
	}
}

func TestTheRealEncryptedWorkbooksDecryptToTheirStoredHashes(t *testing.T) {
	files := os.Getenv("SCOOT_WORKBOOKS")
	if files == "" {
		t.Skip("SCOOT_WORKBOOKS is not set: run scripts/workbook-proof.sh")
	}
	schemes := map[string]int{}
	mac := 0
	listed := encryptedPublicWorkbooks(t)
	for _, w := range listed {
		data, err := os.ReadFile(filepath.Join(files, filepath.FromSlash(w.name)))
		if err != nil {
			t.Fatal(err)
		}
		if got := sum(data); got != w.sha256 {
			t.Fatalf("%s is not the file listed: SHA-256 %s", w.name, got)
		}
		pkg, err := decrypt(data, w.password)
		if err != nil {
			t.Errorf("%s: %v", w.name, err)
			continue
		}
		if got := sum(pkg); got != w.decryptsTo {
			t.Errorf("%s decrypts to %d bytes of SHA-256 %s, want %s", w.name, len(pkg), got, w.decryptsTo)
		}
		// The decrypted workbook is read as any other, both ways.
		cells, err := readWith(filepath.Base(w.name), data, Options{Password: w.password})
		if err != nil {
			t.Errorf("%s decrypts and is not read: %v", w.name, err)
		}
		// With a password that is not its own it does not open, and with
		// none it opens only under Excel's fixed one.
		if _, err := decrypt(data, "not its password"); err != ErrWrongPassword {
			t.Errorf("%s with another password: %v", w.name, err)
		}
		if _, err := decrypt(data, ""); w.password != "" && err != ErrNoPassword {
			t.Errorf("%s with no password: %v", w.name, err)
		}
		how := schemeOf(t, data)
		schemes[how.kind]++
		if how.mac {
			mac++
		}
		t.Logf("%-45s %-8s %s password, decrypts to %d bytes of %s, %d bytes of cells read", w.name, how.kind, how.hashes, len(pkg), w.decryptsTo[:12], len(cells))
	}
	if len(listed) == 0 || schemes["standard"] == 0 || schemes["agile"] == 0 || mac == 0 {
		t.Fatalf("%d workbooks, by scheme %v, %d as Excel for Mac writes: want both schemes and one from Excel for Mac", len(listed), schemes, mac)
	}
	t.Logf("%d real encrypted workbooks decrypt to their stored hashes: %d standard, %d agile, %d as Excel for Mac writes", len(listed), schemes["standard"], schemes["agile"], mac)
}

type schemeFound struct {
	kind, hashes string
	// mac says the two halves of an agile descriptor name different
	// hashes, as Excel for Mac writes them and the published text forbids.
	mac bool
}

func schemeOf(t *testing.T, file []byte) schemeFound {
	t.Helper()
	c, err := openCompoundFile(file)
	if err != nil {
		t.Fatal(err)
	}
	info, err := c.stream(streamInfo, inInfo)
	if err != nil {
		t.Fatal(err)
	}
	how, err := readEncryptionInfo(info)
	if err != nil {
		t.Fatal(err)
	}
	switch s := how.(type) {
	case *standard:
		return schemeFound{kind: "standard", hashes: "SHA1"}
	case *agile:
		pkg, pw := s.pkg.newHash().Size(), s.pw.newHash().Size()
		names := map[int]string{20: "SHA1", 32: "SHA256", 48: "SHA384", 64: "SHA512"}
		return schemeFound{kind: "agile", hashes: names[pkg] + " workbook, " + names[pw], mac: pkg != pw}
	}
	t.Fatal("a scheme of no kind")
	return schemeFound{}
}
