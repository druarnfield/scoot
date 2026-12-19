package ssas_test

// The wording of a source that cannot be reached (SSAS spec #123, section
// 12), where a failure could be taken for a neighbouring one. The five
// messages themselves are tested through `doctor` and `run`.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/druarnfield/scoot/internal/ssas"
	"github.com/druarnfield/scoot/internal/xmla"
	"github.com/druarnfield/scoot/internal/xmla/xmlatest"
)

func TestAFailedOpenIsNotTakenForAnotherStep(t *testing.T) {
	fault := xmlatest.Error{Code: 0xC1060001, Description: "The server said so."}
	for name, tt := range map[string]struct {
		opts     xmlatest.Options
		instance string
		kind     xmla.ErrorKind
		says     string
		not      string
	}{
		"a Browser that hangs up gave no answer": {
			xmlatest.Options{Browser: &xmlatest.Browser{Reply: xmlatest.BrowserHangsUp}}, "FINANCE", xmla.Connection,
			":2382 to look up instance FINANCE: the server closed the connection", "could not connect to",
		},
		"a Browser's fault is not an unknown name": {
			xmlatest.Options{Browser: &xmlatest.Browser{Reply: xmlatest.BrowserFaults}}, "FINANCE", xmla.Refused,
			"0xC10C002E XML for Analysis parser: The INSTANCE_NAME restriction is required", "knows no",
		},
		"a login refused in words keeps them": {
			xmlatest.Options{AuthenticateReply: xmlatest.Fault(fault)}, "", xmla.Refused,
			"0xC1060001 The server said so.", "gives no reason",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := xmlatest.Start(t, tt.opts)
			cfg := config(srv)
			if tt.instance != "" {
				cfg.Port, cfg.Instance = 0, tt.instance
			}
			_, err := ssas.Open(context.Background(), cfg)
			if err == nil {
				t.Fatal("Open succeeded")
			}
			if text := err.Error(); !strings.Contains(text, tt.says) || strings.Contains(text, tt.not) {
				t.Errorf("the error is %q; want %q in it and not %q", text, tt.says, tt.not)
			}
			var xe *xmla.Error
			if !errors.As(err, &xe) || xe.Kind != tt.kind {
				t.Errorf("the client's error under %v: %+v, want kind %v", err, xe, tt.kind)
			}
		})
	}
}

// check is the fixed statement of `doctor`.
const check = `EVALUATE ROW("ok", 1)`

func TestCheckFailsOnAnErrorAfterTheRow(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	fields := []xmlatest.Field{{Name: "[ok]", Type: "xsd:long"}}
	srv.Reply(check, xmlatest.AfterRows(xmlatest.Rowset(fields, row(fields, "1")),
		xmlatest.Exception(xmlatest.Error{Code: 0xC1180016, Description: "Not for this account."})))
	err := open(t, srv).Check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "0xC1180016 Not for this account.") {
		t.Errorf("Check: %v", err)
	}
}

func TestCheckEndsAtItsDeadline(t *testing.T) {
	srv := xmlatest.Start(t, xmlatest.Options{})
	srv.Stall(check, "")
	conn := open(t, srv)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := conn.Check(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Check: %v, want the deadline", err)
	}
}
