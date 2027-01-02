//go:build !scoot_readsplit

package main

import (
	"context"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

// The build the floor's ratio is of measures nothing beside the read, and
// says so when it is asked to record.
func TestTheBuildOfTheRatioMeasuresNothingBesideTheRead(t *testing.T) {
	got, err := landed(t, sold("1", "xsd:double", "1.5"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Split != nil || got.Below != nil {
		t.Errorf("the read gave a split %+v and heard %+v", got.Split, got.Below)
	}
	srv := xmlatest.Start(t, xmlatest.Options{})
	_, err = read(context.Background(), request{
		host: srv.Host(), port: srv.Port(), database: "bench",
		user: xmlatest.Domain + `\` + xmlatest.User, password: xmlatest.Password, statement: sales, language: "mdx",
		record: "a file",
	})
	if err == nil || !strings.Contains(err.Error(), "scoot_readsplit") {
		t.Errorf("asked to record, it gave %v", err)
	}
	if srv.Stats().Connections != 0 {
		t.Error("it connected before it refused")
	}
}
