package pipelinerun

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/project"
)

// A source that refuses the login of a new connection, made for a fetch
// whose first was lost, is asked no more in the run (issue #422; ADR 0020):
// the pipelines after it fail without connecting.
func TestALoginRefusedUnderAnExtractIsNotAskedAgainInTheRun(t *testing.T) {
	refused := &RefusedLogins{}
	source := &project.Source{Name: "drop"}
	first := &run{Request: Request{Source: source, Refused: refused}}
	first.extractFailed(fmt.Errorf("the connection was lost: %w", errors.New("no more is known")))
	if _, is := refused.of("drop"); is {
		t.Fatal("a lost connection was remembered as a refused login")
	}
	first.extractFailed(fmt.Errorf("could not log in: %w", extract.ErrLoginRefused))

	// The source has no type: connecting to it would fail by saying so.
	next := &run{Request: Request{Source: source, Refused: refused}}
	conn, why := next.connectSource(context.Background(), extract.Progress{})
	if conn != nil || !strings.Contains(why, "could not log in: the source refused the login") {
		t.Errorf("the next pipeline run got a connection (%v) or another reason: %q", conn != nil, why)
	}
}
