//go:build scoot_readsplit

package main

import (
	"context"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// Under binary the build that measures counts the decoding of the binary
// tokens as a part of its own (#597), which is among the parts that are
// all the moments, and hears the reply below the seal as compressed binary
// XML. Under text that part is there and has nothing.
func TestTheBuildThatMeasuresCountsTheBinaryTokensApart(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Reply(sales, xmlatest.Rowset([]xmlatest.Field{customer, amount}, manySold(300_000)...))
	split := func(as string) result {
		t.Helper()
		got, err := read(context.Background(), request{
			host: srv.Host(), port: srv.Port(), database: "bench",
			user: xmlatest.Domain + `\` + xmlatest.User, password: xmlatest.Password,
			statement: sales, language: "mdx", digest: true, responseEncoding: as,
		})
		if err != nil {
			t.Fatal(err)
		}
		if got.Split == nil || got.Below == nil {
			t.Fatalf("under %s the split is %+v and what was heard %+v", as, got.Split, got.Below)
		}
		var parts int64
		for _, n := range got.Split.Parts {
			parts += n
		}
		if _, named := got.Split.Parts["tokens"]; !named || parts != got.Split.Samples || len(got.Split.Parts) != 9 {
			t.Errorf("under %s the parts are %v, which come to %d of %d samples", as, got.Split.Parts, parts, got.Split.Samples)
		}
		return got
	}
	binary, text := split("binary"), split("text")
	if binary.Below.Type != xmlatest.ContentTypeBinaryCompressed || text.Below.Type != xmlatest.ContentTypeCompressed {
		t.Errorf("the replies were heard as %q under binary and %q under text", binary.Below.Type, text.Below.Type)
	}
	if binary.Split.Parts["tokens"] == 0 || binary.Split.Parts["tokens"] < binary.Split.Parts["xml"] {
		t.Errorf("under binary the parts are %v: the binary tokens are not where the rows were read", binary.Split.Parts)
	}
	if text.Split.Parts["tokens"] != 0 || text.Split.Parts["xml"] == 0 {
		t.Errorf("under text the parts are %v", text.Split.Parts)
	}
	if binary.Digest != text.Digest || binary.Rows != 300_000 {
		t.Errorf("under binary %d rows landed with the digest %s, and under text the digest is %s", binary.Rows, binary.Digest, text.Digest)
	}
}
