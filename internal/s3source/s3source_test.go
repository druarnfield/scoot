package s3source_test

// The s3 driver against the S3-compatible store of the tests (issue #423):
// the one suite of list-and-fetch cases every file source kind passes, and
// then what is this kind's own. Each test skips itself without the store.
// No request leaves the machine: the store is a container on loopback, and
// every name of a bucket, a region and a key is made up.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/filesource"
	"github.com/druarnfield/scoot/internal/filesource/drivertest"
	"github.com/druarnfield/scoot/internal/s3source"
	"github.com/druarnfield/scoot/internal/s3source/s3test"
	"github.com/druarnfield/scoot/internal/testdb"
)

func connect(t *testing.T, cfg s3source.Config) *s3source.Driver {
	t.Helper()
	driver, err := s3source.Connect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { driver.Close() })
	return driver
}

func put(files []drivertest.Seed) []s3test.File {
	var out []s3test.File
	for _, f := range files {
		out = append(out, s3test.File{Name: f.Name, Content: f.Content})
	}
	return out
}

func TestAnS3SourcePassesTheSuiteOfEveryKind(t *testing.T) {
	store := s3test.Find(t)
	// An object's modified time is when it was put, and nothing sets it: the
	// suite holds it to be near this machine's now, whatever the seed's.
	drivertest.Run(t, func(t *testing.T, files []drivertest.Seed) filesource.Driver {
		return connect(t, store.Config(store.Root(t, put(files)...)))
	}, func(listed, _ time.Time) bool {
		age := time.Since(listed)
		return age > -5*time.Minute && age < 5*time.Minute
	}, drivertest.NoFolders{})
}

// The comparison of two listings leans on a time that does not move between
// them.
func TestTwoListingsGiveAnObjectTheSameModifiedTime(t *testing.T) {
	store := s3test.Find(t)
	root := store.Root(t, s3test.File{Name: "2026/orders.csv", Content: []byte("id\n1\n")})
	driver := connect(t, store.Config(root))
	first, err := driver.List(context.Background(), "", true)
	if err != nil || len(first) != 1 {
		t.Fatalf("the listing gave %+v and %v, want one file", first, err)
	}
	again, err := driver.List(context.Background(), "", true)
	if err != nil || len(again) != 1 {
		t.Fatalf("a second listing gave %+v and %v, want one file", again, err)
	}
	if !again[0].Modified.Equal(first[0].Modified) || first[0].Modified.IsZero() {
		t.Errorf("two listings give the modified times %s and %s", first[0].Modified, again[0].Modified)
	}
}

// A listing gives each object's ETag, and a fetch asks for the one that was
// listed: when the name holds another object by then, the fetch fails as a
// file that changed, and is not tried again as a lost connection is.
func TestAFetchAsksForTheETagThatWasListed(t *testing.T) {
	store := s3test.Find(t)
	root := store.Root(t, s3test.File{Name: "2026/orders.csv", Content: []byte("id\n1\n")})
	driver := connect(t, store.Config(root))
	listed, err := driver.List(context.Background(), "2026/", false)
	if err != nil || len(listed) != 1 || listed[0].ETag == "" {
		t.Fatalf("the listing gave %+v and %v, want one file with its ETag", listed, err)
	}
	var got bytes.Buffer
	if err := driver.FetchListed(context.Background(), listed[0], &got); err != nil || got.String() != "id\n1\n" {
		t.Fatalf("a fetch of the file as listed gave %q and %v", got.String(), err)
	}

	// The same size, so that only the ETag tells the two apart.
	store.Put(t, root, s3test.File{Name: "2026/orders.csv", Content: []byte("id\n2\n")})
	got.Reset()
	err = driver.FetchListed(context.Background(), listed[0], &got)
	if err == nil || !strings.Contains(err.Error(), "2026/orders.csv changed while it was fetched") {
		t.Errorf("a fetch by a stale ETag gave %v, want a file that changed while it was fetched", err)
	}
	if errors.Is(err, filesource.ErrLost) {
		t.Errorf("a file that changed is marked a lost connection, and would be fetched again: %v", err)
	}
	if got.Len() != 0 {
		t.Errorf("%d bytes of the other object were written", got.Len())
	}
	// A second listing gives the new object's ETag, and it is another.
	again, err := driver.List(context.Background(), "2026/", false)
	if err != nil || len(again) != 1 || again[0].ETag == listed[0].ETag {
		t.Errorf("the listing after gave %+v and %v, want another ETag than %s", again, err, listed[0].ETag)
	}
}

func TestAListingOfMoreThanOnePageIsReadWhole(t *testing.T) {
	store := s3test.Find(t)
	var files []s3test.File
	var want []string
	for i := range 7 {
		name := fmt.Sprintf("2026/orders-%02d.csv", i+1)
		files, want = append(files, s3test.File{Name: name, Content: []byte("id\n")}), append(want, name)
	}
	files = append(files, s3test.File{Name: "2026/q4/returns.csv", Content: []byte("id\n")})
	driver := connect(t, store.Config(store.Root(t, files...)))
	s3source.Pages(t, 2)
	for _, deep := range []bool{false, true} {
		listed, err := driver.List(context.Background(), "2026/", deep)
		if err != nil {
			t.Fatalf("List(deep %v): %v", deep, err)
		}
		var got []string
		for _, f := range listed {
			got = append(got, f.Name)
		}
		wanted := want
		if deep {
			wanted = append(slices.Clone(want), "2026/q4/returns.csv")
		}
		if !slices.Equal(got, wanted) {
			t.Errorf("a listing of two names a page (deep %v) gave %v, want %v", deep, got, wanted)
		}
	}
}

// The keys of the source file are the only credential, and its endpoint and
// region the only address: what the SDK's own configuration would find in
// the environment or in a profile is not read.
func TestNoCredentialOrAddressOfTheEnvironmentIsRead(t *testing.T) {
	store := s3test.Find(t)
	root := store.Root(t, s3test.File{Name: "orders.csv", Content: []byte("id\n")})
	profile := filepath.Join(t.TempDir(), "credentials")
	text := "[default]\naws_access_key_id = " + testdb.S3KeyID + "\naws_secret_access_key = " + store.Secret + "\nregion = " + testdb.S3Region + "\n"
	if err := os.WriteFile(profile, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	// The environment holds nonsense: the source's own keys still work.
	for name, value := range map[string]string{
		"AWS_ACCESS_KEY_ID": "NOTTHEKEY", "AWS_SECRET_ACCESS_KEY": "not-the-secret", "AWS_SESSION_TOKEN": "not-a-token",
		"AWS_REGION": "nowhere-9", "AWS_DEFAULT_REGION": "nowhere-9", "AWS_PROFILE": "nobody",
		"AWS_ENDPOINT_URL": "http://127.0.0.1:1", "AWS_ENDPOINT_URL_S3": "http://127.0.0.1:1",
		"AWS_SHARED_CREDENTIALS_FILE": filepath.Join(t.TempDir(), "none"), "AWS_CONFIG_FILE": filepath.Join(t.TempDir(), "none"),
		"HTTP_PROXY": "http://127.0.0.1:1", "HTTPS_PROXY": "http://127.0.0.1:1", "NO_PROXY": "",
	} {
		t.Setenv(name, value)
	}
	if err := connect(t, store.Config(root)).Check(context.Background()); err != nil {
		t.Errorf("with nonsense in the environment, the source's own keys gave %v", err)
	}

	// The environment and a profile hold the right keys, and the source
	// file wrong ones: the store refuses them.
	for name, value := range map[string]string{
		"AWS_ACCESS_KEY_ID": testdb.S3KeyID, "AWS_SECRET_ACCESS_KEY": store.Secret, "AWS_SESSION_TOKEN": "",
		"AWS_REGION": testdb.S3Region, "AWS_DEFAULT_REGION": testdb.S3Region, "AWS_PROFILE": "default",
		"AWS_ENDPOINT_URL": store.Endpoint, "AWS_ENDPOINT_URL_S3": store.Endpoint,
		"AWS_SHARED_CREDENTIALS_FILE": profile, "AWS_CONFIG_FILE": profile,
	} {
		t.Setenv(name, value)
	}
	for name, change := range map[string]func(*s3source.Config){
		"a wrong secret": func(c *s3source.Config) { c.SecretAccessKey = "not-the-secret" },
		"a wrong key id": func(c *s3source.Config) { c.AccessKeyID = "NOTTHEKEY" },
		"no keys at all": func(c *s3source.Config) { c.AccessKeyID, c.SecretAccessKey = "", "" },
	} {
		cfg := store.Config(root)
		change(&cfg)
		err := connect(t, cfg).Check(context.Background())
		var failed *s3source.Error
		if !errors.As(err, &failed) || failed.Part != s3source.PartKey || !failed.Refused {
			t.Errorf("%s, with the right keys in the environment and in a profile: got %v, want the store to refuse the key", name, err)
		}
	}
	wrong := store.Config(root)
	wrong.Region = "nowhere-9"
	err := connect(t, wrong).Check(context.Background())
	var failed *s3source.Error
	if !errors.As(err, &failed) || failed.Part != s3source.PartRegion || !strings.Contains(err.Error(), "nowhere-9") {
		t.Errorf("a wrong region, with the right one in the environment: got %v, want the store to refuse the region, named", err)
	}
}

// large is content no two parts of which are alike.
func large(size int) []byte {
	out := make([]byte, size)
	for i := range out {
		out[i] = byte(i*7 + i>>8 + i>>16)
	}
	return out
}

// Scoot has the SDK check what arrives against the checksum the store holds:
// bytes that are not the ones it was made of fail the fetch.
func TestBytesChangedUnderAStoredChecksumFailTheFetch(t *testing.T) {
	store := s3test.Find(t)
	content := large(1 << 20)
	root := store.Root(t, s3test.File{Name: "orders.bin", Content: content})

	// Through the relay as it is, the bytes arrive and are taken.
	_, cfg := relayed(t, store, root)
	var got bytes.Buffer
	if err := connect(t, cfg).Fetch(context.Background(), "orders.bin", &got); err != nil || !bytes.Equal(got.Bytes(), content) {
		t.Fatalf("a fetch through the relay gave %d bytes and %v", got.Len(), err)
	}

	// One byte of the object's middle is another on the way.
	r, cfg := relayed(t, store, root)
	changeByte(r, 600<<10)
	got.Reset()
	err := connect(t, cfg).Fetch(context.Background(), "orders.bin", &got)
	if err == nil {
		t.Fatalf("a fetch of %d bytes, one of them changed under the store's checksum, gave no error", got.Len())
	}
	if !strings.Contains(err.Error(), "orders.bin") || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("got %v, want an error that names orders.bin and the checksum", err)
	}
}

// An object uploaded in parts has no checksum of its whole, and the SDK
// warns of that on every read of one: the line is kept out of scoot's log.
func TestAReadOfAnObjectUploadedInPartsLogsNothing(t *testing.T) {
	store := s3test.Find(t)
	first, second := large(5<<20), []byte("the last part\n")
	root := store.Root(t)
	store.PutInParts(t, root, "parts.bin", first, second)
	logged := s3source.SDKLines(t)
	driver := connect(t, store.Config(root))
	var got bytes.Buffer
	if err := driver.Fetch(context.Background(), "parts.bin", &got); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if want := append(slices.Clone(first), second...); !bytes.Equal(got.Bytes(), want) {
		t.Errorf("the fetch gave %d bytes, want the %d of both parts", got.Len(), len(want))
	}
	if lines := logged(); len(lines) != 0 {
		t.Errorf("the SDK logged %q of a read of an object uploaded in parts, want nothing", lines)
	}
}
