package extract

import (
	"testing"

	"github.com/druarnfield/scoot/internal/project"
)

// What an s3 source records as its host is compared for ever, so it is an
// address and no sentence (the owner's ruling on the calls of file sources
// spec #394, entry 12): s3://BUCKET in S3 itself, and HOST:PORT/BUCKET at a
// store of another address. The names are made up.
func TestAnS3SourceRecordsAnAddressAndNoSentence(t *testing.T) {
	for name, c := range map[string]struct {
		cfg  project.ResolvedS3Source
		want string
	}{
		"S3 itself":                {project.ResolvedS3Source{Bucket: "example-archive"}, "s3://example-archive"},
		"S3 itself, in a region":   {project.ResolvedS3Source{Bucket: "example-archive", Region: "eu-west-2"}, "s3://example-archive"},
		"a store":                  {project.ResolvedS3Source{Bucket: "example-archive", Endpoint: "https://store.example:7070"}, "store.example:7070/example-archive"},
		"the same store over http": {project.ResolvedS3Source{Bucket: "example-archive", Endpoint: "http://store.example:7070"}, "store.example:7070/example-archive"},
		"a store with no port":     {project.ResolvedS3Source{Bucket: "example-archive", Endpoint: "https://store.example"}, "store.example/example-archive"},
	} {
		if got := s3Host(c.cfg); got != c.want {
			t.Errorf("%s: the host recorded is %q, want %q", name, got, c.want)
		}
	}
}
