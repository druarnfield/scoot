package workbook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// cancelBook is a workbook whose first sheet holds these rows.
func cancelBook(t *testing.T, how reading, rows string) *Book {
	t.Helper()
	p := base()
	p[sheet1] = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` + rows + `</sheetData></worksheet>`
	data := pack(t, p, packing{})
	b, err := readThrough(madeUp, bytes.NewReader(data), int64(len(data)), Options{}, how)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A pass over a sheet is stopped at the next row of the part by a cancel
// (#465), whose cause comes back as it is.
func TestACancelStopsThePassOverASheetAtItsNextRow(t *testing.T) {
	const three = `<row r="1"><c r="A1"><v>1</v></c></row><row r="2"><c r="A2"><v>2</v></c></row><row r="3"><c r="A3"><v>3</v></c></row>`
	why := errors.New("the run was cancelled")
	for name, how := range map[string]reading{"the tokenizer": tokenizer{}, "encoding/xml": viaXML{}} {
		ctx, cancel := context.WithCancelCause(context.Background())
		var seen []int32
		_, err := cancelBook(t, how, three).Rows(ctx, 0, func(r *Row) error {
			seen = append(seen, r.N)
			cancel(why)
			return nil
		})
		if err != why || len(seen) != 1 {
			t.Errorf("%s: got %v after rows %v, want the cancel's cause after row 1", name, err, seen)
		}
		if _, err := cancelBook(t, how, three).Layout(ctx, 0); err != why {
			t.Errorf("%s: the layout gave %v, want the cancel's cause", name, err)
		}
	}
}

// Rows that hold no cell are never handed over, so only the pass itself can
// see a cancel among them.
func TestACancelIsSeenAmongRowsThatHoldNoCell(t *testing.T) {
	why := errors.New("the run was cancelled")
	ctx, cancel := context.WithCancelCause(context.Background())
	_, err := cancelBook(t, tokenizer{}, `<row r="1"><c r="A1"><v>1</v></c></row><row r="2"/><row r="3"></row>`).Rows(ctx, 0, func(*Row) error {
		cancel(why)
		return nil
	})
	if err != why {
		t.Errorf("got %v, want the cancel's cause", err)
	}
}

// asked is a context that is cancelled from the second time it is asked, so
// that a cancel comes part of the way through a pass that hands over no row.
type asked struct {
	context.Context
	times int
}

func (a *asked) Err() error {
	if a.times++; a.times > 1 {
		return context.Canceled
	}
	return nil
}

// The layout is read ahead by stepping over the cells, a windowful at a time.
func TestACancelStopsTheLayoutReadAheadPartOfTheWayOverTheCells(t *testing.T) {
	var rows strings.Builder
	for n := 1; rows.Len() < 4*windowSize; n++ {
		fmt.Fprintf(&rows, `<row r="%d"><c r="A%d"><v>1</v></c></row>`, n, n)
	}
	ctx := &asked{Context: context.Background()}
	_, err := cancelBook(t, tokenizer{}, rows.String()).Layout(ctx, 0)
	if err != context.Canceled || ctx.times > 3 {
		t.Errorf("got %v after the context was asked %d times, want the cancel the second time", err, ctx.times)
	}
}
