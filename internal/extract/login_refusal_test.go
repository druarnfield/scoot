package extract_test

// What the pipelines after a refused login are told (issue #451): what the
// source said, and nothing of the attempts of the pipeline that asked.

import (
	"errors"
	"testing"

	"github.com/druarnfield/scoot/internal/extract"
	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla"
)

// worded is an error in other words, as scoot's readers give their clients'.
type worded struct {
	text string
	err  error
}

func (w worded) Error() string { return w.text }
func (w worded) Unwrap() error { return w.err }

func TestALoginRefusalHoldsNothingOfTheAttemptsMade(t *testing.T) {
	const said = "the server refused the account"
	refused := worded{said, &xmla.Error{Kind: xmla.Refused}}
	for name, err := range map[string]error{
		"asked at once":          refused,
		"asked a second time":    &ssas.AttemptsError{Attempts: 2, Err: refused},
		"asked again at a chunk": &ssas.ChunkError{Err: &ssas.AttemptsError{Attempts: 2, Err: refused}},
		"asked first at a chunk": &ssas.ChunkError{Err: refused},
	} {
		t.Run(name, func(t *testing.T) {
			if got, is := extract.LoginRefusal(extract.SSASFailure(err)); !is || got != said {
				t.Errorf("%q and %t, want %q", got, is, said)
			}
		})
	}
	if got, is := extract.LoginRefusal(&ssas.AttemptsError{Attempts: 3, Err: errors.New("the connection was lost")}); is || got != "" {
		t.Errorf("a lost connection is a refused login that said %q", got)
	}
}
