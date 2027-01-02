//go:build scoot_floor_release

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The build of the release the floor is measured against has no response
// encoding to ask for: it reads when it is asked for none, and refuses to
// be asked for one before it connects. Run with go test -tags
// scoot_floor_release.
func TestTheReleasesBuildRefusesAResponseEncoding(t *testing.T) {
	if _, err := landed(t, sold("1", "xsd:double", "1.5")); err != nil {
		t.Errorf("asked for nothing, it gave %v", err)
	}
	srv := xmlatest.Start(t, xmlatest.Options{})
	_, err := read(context.Background(), request{
		host: srv.Host(), port: srv.Port(), database: "bench",
		user: xmlatest.Domain + `\` + xmlatest.User, password: xmlatest.Password,
		statement: sales, language: "mdx", responseEncoding: "binary",
	})
	if err == nil || !strings.Contains(err.Error(), "has no response encoding to ask for") {
		t.Errorf("asked for binary, it gave %v", err)
	}
	if srv.Stats().Connections != 0 {
		t.Error("it connected before it refused")
	}
}
