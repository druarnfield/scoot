package recordproto

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/druarnfield/scoot/internal/mssql"
)

// The kinds of load state held as documents. The strategy, the grouping and
// the merge key are load state too, and stay columns of targets.
const (
	Watermark    = "watermark"
	NewestPeriod = "newest_period"
	Fingerprints = "fingerprints"
)

type WatermarkV1 struct {
	Column string  `json:"column"`
	Family string  `json:"family"`
	Value  *string `json:"value"`
	Source string  `json:"source"`
	Reads  string  `json:"reads"`
}

// WatermarkV2 is imagined: it adds the source column's exact type, which
// transcript 05 shows is needed. Old records do not know it: null.
type WatermarkV2 struct {
	Column     string  `json:"column"`
	Family     string  `json:"family"`
	SourceType *string `json:"source_type"`
	Value      *string `json:"value"`
	Source     string  `json:"source"`
	Reads      string  `json:"reads"`
}

type NewestPeriodV1 struct {
	Column  string  `json:"column"`
	Period  string  `json:"period"`
	Written string  `json:"written"`
	Newest  *string `json:"newest"`
	Source  string  `json:"source"`
	Reads   string  `json:"reads"`
}

// NewestPeriodV2 is imagined: it adds the month the year starts in, which
// decides whether a period has begun (#259). Unlike the source type this is
// no unknown: every record of format 1 was made by the calendar year.
type NewestPeriodV2 struct {
	Column     string  `json:"column"`
	Period     string  `json:"period"`
	YearStarts int     `json:"year_starts"`
	Written    string  `json:"written"`
	Newest     *string `json:"newest"`
	Source     string  `json:"source"`
	Reads      string  `json:"reads"`
}

// FingerprintsV1 is the settings of the fingerprints. The hashing method is
// not here but on each row of the table: see transcript 04.
type FingerprintsV1 struct {
	Grouping []string `json:"grouping"`
	Columns  []string `json:"columns"`
}

func must(v any) []byte { b, _ := json.Marshal(v); return b }

// upgrades[kind][n] takes a document from format n to n+1. An entry is never
// edited once released, and never removed.
var upgrades = map[string]map[int]func([]byte) ([]byte, error){
	Watermark: {1: func(doc []byte) ([]byte, error) {
		w, err := decode[WatermarkV1](doc)
		return must(WatermarkV2{Column: w.Column, Family: w.Family, Value: w.Value, Source: w.Source, Reads: w.Reads}), err
	}},
	NewestPeriod: {1: func(doc []byte) ([]byte, error) {
		p, err := decode[NewestPeriodV1](doc)
		return must(NewestPeriodV2{Column: p.Column, Period: p.Period, YearStarts: 1, Written: p.Written, Newest: p.Newest, Source: p.Source, Reads: p.Reads}), err
	}},
}

func decode[T any](doc []byte) (T, error) {
	var v T
	d := json.NewDecoder(bytes.NewReader(doc))
	d.DisallowUnknownFields()
	err := d.Decode(&v)
	return v, err
}

// check decodes a document strictly in the format the engine writes.
func check(kind string, format int, doc []byte) (err error) {
	switch fmt.Sprintf("%s/%d", kind, format) {
	case "watermark/1":
		_, err = decode[WatermarkV1](doc)
	case "watermark/2":
		_, err = decode[WatermarkV2](doc)
	case "newest_period/1":
		_, err = decode[NewestPeriodV1](doc)
	case "newest_period/2":
		_, err = decode[NewestPeriodV2](doc)
	case "fingerprints/1":
		_, err = decode[FingerprintsV1](doc)
	default:
		err = fmt.Errorf("no such format")
	}
	return err
}

// Record is one piece of load state, upgraded to the engine's format.
type Record struct {
	ID       int64
	Format   int    // as stored
	Stored   string // as stored
	Document []byte // as the engine reads it
}

// Damaged is a record behind the version gate that cannot be read (#249, 5).
type Damaged struct{ Target, Kind, Why string }

func (d *Damaged) Error() string {
	return fmt.Sprintf("the load state %q of %s is damaged: %s", d.Kind, d.Target, d.Why)
}

// ReadLoadState reads every kind the target has, declared or not: a kind that
// is no longer declared has rules too, and one nobody knows is damage.
func ReadLoadState(ctx context.Context, r mssql.Executor, e Engine, project, target string) (map[string]Record, error) {
	rows, err := r.Query(ctx, fmt.Sprintf("SELECT load_state_id, kind, format, document FROM _scoot.load_state WHERE project = %s AND target = %s", lit(project), lower(target)))
	if err != nil {
		return nil, err
	}
	found := map[string]Record{}
	for _, row := range rows {
		kind, format := mssql.String(row[1]), int(mssql.Int(row[2]))
		rec := Record{ID: mssql.Int(row[0]), Format: format, Stored: mssql.String(row[3])}
		current, known := e.Formats[kind]
		if !known {
			return nil, &Damaged{target, kind, "this engine knows no such kind, and the schema version says it should"}
		}
		if format < 1 || format > current {
			return nil, &Damaged{target, kind, fmt.Sprintf("it is in format %d, and this engine knows 1 to %d", format, current)}
		}
		rec.Document = []byte(rec.Stored)
		for f := format; err == nil && f < current; f++ {
			rec.Document, err = upgrades[kind][f](rec.Document)
		}
		if err == nil {
			err = check(kind, current, rec.Document)
		}
		if err != nil {
			return nil, &Damaged{target, kind, err.Error()}
		}
		found[kind] = rec
	}
	return found, nil
}
