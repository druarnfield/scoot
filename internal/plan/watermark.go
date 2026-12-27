package plan

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/druarnfield/scoot/internal/definition"
	"github.com/druarnfield/scoot/internal/engine"
	"github.com/druarnfield/scoot/internal/numtext"
	"github.com/druarnfield/scoot/internal/project"
	"github.com/druarnfield/scoot/internal/source"
)

// Watermark is where a merge with a watermark starts to read.
type Watermark struct {
	// Column is the source's column, and SourceType its type as a watermark
	// records it.
	Column     source.Column
	Family     source.Family
	SourceType string
	// Reads is what the pipeline reads, as a watermark records it.
	Reads string
	// Record is the recorded watermark, which stays if no row read has a value;
	// nil when there is none for this column, and under a full refresh or a
	// reread, which pass over it.
	Record *source.Watermark
	// Overlap is how far below the recorded value the read starts, as the
	// pipeline declares it; the zero Overlap is none.
	Overlap source.Overlap
	// From is the value the read starts from, itself included; nil when every
	// row is read.
	From   *string
	Reason engine.ReadReason
}

// Result is the watermark as a plan's result says it.
func (w *Watermark) Result() *engine.PlanWatermark {
	if w == nil {
		return nil
	}
	out := &engine.PlanWatermark{Column: w.Column.Name, ReadsFrom: w.From, Reason: w.Reason}
	if w.Record != nil {
		out.Recorded = w.Record.Value
	}
	if w.Overlap != (source.Overlap{}) {
		overlap := w.Overlap.String()
		out.Overlap = &overlap
	}
	return out
}

// Start is where the read starts, for the source query; nil when every row is
// read.
func (w *Watermark) Start() *source.Start {
	if w.From == nil {
		return nil
	}
	start := &source.Start{Column: w.Column, Value: *w.From}
	// A value that was given is one of the type the column has now.
	if w.Reason == engine.ReadFromRecord && !strings.EqualFold(w.Record.SourceType, w.SourceType) {
		start.ReadAs = w.Record.SourceType
	}
	return start
}

// watermarkColumn finds the column a merge pipeline declares as its
// watermark, or blocks it: one that is not in the extract, or whose type
// cannot carry a watermark. It is the same on a first run as on any other. An
// override of the column does not count: the value is the source's.
func watermarkColumn(in Input, src Source, def definition.Definition) (*Watermark, Decision) {
	if in.Strategy != project.StrategyMerge || in.Watermark == "" {
		return nil, Decision{}
	}
	at := def.Find(in.Watermark)
	if at < 0 {
		return nil, blocked(engine.BlockInvalidWatermark,
			"the watermark of %s cannot be used: column %s is not in the extract of %s", in.Pipeline, in.Watermark, src.Object)
	}
	// A definition has the extract's columns, in the extract's order.
	w := &Watermark{Column: src.Columns[at], SourceType: def.Columns[at].SourceType, Reads: src.reads()}
	switch kind := src.kind(); kind {
	case project.SourceSQLServer:
		w.Family = source.SQLServerWatermark(w.Column)
	case project.SourceOracle:
		w.Family = source.OracleWatermark(w.Column)
		if src.Query {
			w.Family = source.OracleQueryWatermark(w.Column)
		}
	case project.SourceSSAS:
		// Refused by validate: no statement can be given a filter.
	case project.SourceLocal, project.SourceSFTP, project.SourceFTP, project.SourceS3:
		// The column's type is the one it lands as: declared, or for a
		// Parquet column with no entry the file's own. The watermark is only
		// the age of a row (ADR 0022), so it needs an order and no more, and
		// a rowversion is no type a file's column can have.
		c, is := def.Columns[at], "is"
		if c.Declared != nil {
			is = "is declared"
		}
		name := c.Type
		if t, err := definition.ParseWritableType(c.Type); err == nil {
			name = t.Name
		}
		if f := source.SQLServerWatermark(source.Column{Type: name}); f == source.FamilyNumber || f == source.FamilyDatetime {
			w.Family = f
			return w, Decision{}
		}
		return nil, blocked(engine.BlockInvalidWatermark,
			"the watermark of %s cannot be used: column %s %s %s; name a column that holds a whole or exact number, a date, or a date and time without a time zone",
			in.Pipeline, w.Column.Name, is, c.Type)
	default:
		panic(&project.UnnamedKindError{Switch: "the watermark's type family", Kind: kind})
	}
	if w.Family == "" {
		return nil, blocked(engine.BlockInvalidWatermark,
			"the watermark of %s cannot be used: column %s is %s; name a column that holds a whole or exact number, a date, a date and time without a time zone, or a rowversion",
			in.Pipeline, w.Column.Name, w.SourceType)
	}
	w.Overlap = in.Overlap
	return w, misfitOverlap(in, w)
}

// misfitOverlap blocks a pipeline whose overlap cannot be taken off its
// watermark, on a first run as on any other.
func misfitOverlap(in Input, w *Watermark) Decision {
	if w.Overlap == (source.Overlap{}) || w.Overlap.Fits(w.Family) {
		return Decision{}
	}
	fits := "give a whole number of minutes, hours or days, such as 2 hours"
	switch w.Family {
	case source.FamilyNumber:
		fits = "give a whole number alone, such as 100"
	case source.FamilyRowversion:
		fits = "a rowversion takes no overlap, so take overlap out"
	}
	return blocked(engine.BlockInvalidWatermark, "the overlap of %s cannot be used: it is %s, and the watermark column %s is %s; %s",
		in.Pipeline, w.Overlap, w.Column.Name, w.SourceType, fits)
}

// less is a recorded value less the overlap. An SSAS source has no watermark,
// so it is not among the kinds.
func (w *Watermark) less(in Input, value string) *string {
	var from string
	switch kind := in.Source.kind(); kind {
	case project.SourceSQLServer:
		from = source.SQLServerLess(w.Column, value, w.Overlap)
	case project.SourceOracle:
		from = source.OracleLess(w.Column, value, w.Overlap)
	default:
		panic(&project.UnnamedKindError{Switch: "the overlap", Kind: kind})
	}
	return &from
}

// cut is a start held to what its column can hold: the value the read then
// compares with. An SSAS source has none here either.
func cut(src Source, start source.Start) string {
	switch kind := src.kind(); kind {
	case project.SourceSQLServer:
		return source.SQLServerCut(start)
	case project.SourceOracle:
		return source.OracleCut(start)
	default:
		panic(&project.UnnamedKindError{Switch: "the cut of a reread's start", Kind: kind})
	}
}

// startAt decides where the read of a pipeline with a watermark starts, once
// it is decided that it runs. A read of every row that nobody asked for is a
// surprise worth a warning, and no more: reading a row again loads nothing
// twice, so it stops nothing. A reread is asked for: it says why in
// Decision.Reread instead, and passes over the record. One from a value is
// blocked where every row would be read.
func (d *Decision) startAt(in Input, w *Watermark) {
	if w == nil || d.Block != nil || d.Skip != nil {
		return
	}
	d.Watermark = w
	t := in.Target
	var why string
	switch was := t.Watermark; {
	case d.FirstRun:
		w.Reason = engine.ReadFirstRun
	case d.Action == engine.ActionDiscardAndReload:
		w.Reason = engine.ReadFullRefresh
	case in.Reread && t.LoadStateDamage != "":
		w.Reason = engine.ReadReread
	case was == nil:
		w.Reason = engine.ReadWatermarkMissing
		why = fmt.Sprintf("no watermark is recorded for %s", t.Name)
	case !strings.EqualFold(was.Column, w.Column.Name) || was.Family != w.Family:
		w.Reason = engine.ReadWatermarkChanged
		why = fmt.Sprintf("the watermark recorded for %s is of %s (%s), and the pipeline declares %s (%s)", t.Name, was.Column, was.Family, w.Column.Name, w.Family)
	case was.Value != nil && !strings.EqualFold(was.SourceType, w.SourceType) && !source.HoldsWatermark(w.Column, *was.Value):
		// The source's type became narrower. A filter made from the value
		// would be an error on every run.
		w.Reason = engine.ReadWatermarkChanged
		why = fmt.Sprintf("the watermark recorded for %s is %s, read as %s, and %s is %s now and cannot hold it",
			t.Name, numtext.Watermark(*was.Value), was.SourceType, w.Column.Name, w.SourceType)
	case d.adds() != nil:
		// From the record on, the rows below it would keep NULL there.
		w.Reason, w.Record = engine.ReadColumnAdded, was
		why = fmt.Sprintf("%s new to %s, and a row it holds gets a value there only by being read again", list(d.adds(), "is", "are"), t.Name)
	case was.Value == nil:
		w.Reason, w.Record = engine.ReadNoValueRecorded, was
		// No surprise, and so no warning: the run before read every row too.
		d.readsAll = fmt.Sprintf("the watermark recorded for %s has no value", t.Name)
		if in.Reread || in.RereadFrom != "" {
			why = d.readsAll
		}
	case in.Reread:
		w.Reason = engine.ReadReread
	default:
		w.Reason, w.Record, w.From = engine.ReadFromRecord, was, w.less(in, *was.Value)
	}
	if in.RereadFrom != "" {
		if d.rereadFrom(in, w, why); d.Block != nil {
			return
		}
	}
	if w.From != nil {
		d.warnOfAChangedSource(in, w)
	}
	if why != "" {
		d.readsAll = why
	}
	if in.Reread {
		w.Record = nil
		return
	}
	if why != "" {
		d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnReadsEveryRow, Message: fmt.Sprintf(
			"%s: this run reads every row of %s once and records a watermark on %s; a row it reads again replaces itself",
			why, in.Source.Object, w.Column.Name)})
	}
}

// agedBy gives the decision of a merge over data files its watermark, which
// is only the age of a row: by it duplicate_keys: newest tells the newest row
// of a key. No read starts from it and no value of it is recorded, so a run
// and a plan show no watermark.
func (d *Decision) agedBy(w *Watermark) {
	if w == nil || d.Block != nil || d.Skip != nil {
		return
	}
	d.AgedBy = w
}

// NewestBy is the watermark by which a merge that keeps the newest row of
// each key tells which that is: the one its read starts from, or the one that
// is only the age of a row. Nil when the pipeline declares none.
func (d Decision) NewestBy() *Watermark {
	if d.AgedBy != nil {
		return d.AgedBy
	}
	return d.Watermark
}

// reads is what the pipeline reads of the source, as a watermark records it:
// the table as declared, or the SHA-256 of the query.
func (s Source) reads() string {
	if s.Query {
		return s.QuerySHA256
	}
	return s.Object
}

// querySHA256 is how a watermark records a query, which no table is named as.
var querySHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// warnOfAChangedSource warns when a read goes on from a watermark that was
// recorded from another source, table or query. The read is the usual one: a
// row the change brings in above the watermark is read, and one below it is
// not, which nothing else would say.
func (d *Decision) warnOfAChangedSource(in Input, w *Watermark) {
	was, src := w.Record, in.Source
	if was.Source == src.Name && was.Reads == w.Reads {
		return
	}
	wasQuery := querySHA256.MatchString(was.Reads)
	var changed string
	if src.Query && wasQuery && was.Source == src.Name {
		changed = fmt.Sprintf("%s is not the text the watermark of %s was recorded from (an edited comment counts)", src.Object, in.Target.Name)
	} else {
		before, now := was.Reads, src.Object
		if wasQuery {
			before = "a query"
		}
		if was.Source != src.Name {
			before += " of the source " + was.Source
			now += " of the source " + src.Name
		}
		changed = fmt.Sprintf("what %s reads was %s when the watermark of %s was recorded, and is now %s", in.Pipeline, before, in.Target.Name, now)
	}
	reads := "reads on from the watermark"
	if w.Reason == engine.ReadReread {
		reads = "reads from " + numtext.Watermark(*w.From) + " on"
	}
	d.sourceChanged = changed + ": this run " + reads
	d.Warnings = append(d.Warnings, engine.Warning{Code: engine.WarnSourceChanged, Message: d.sourceChanged +
		", and a row the change brings in below it is not loaded until it changes; run with --reread to read every row again"})
}

// sweepLooksBelow rewords that warning for a run whose sweep compares: the
// rows the change brings in below the watermark are looked for, so only a
// change the comparison cannot see is left to a reread (#321, section 7).
func (d *Decision) sweepLooksBelow() {
	for i, w := range d.Warnings {
		if w.Code == engine.WarnSourceChanged && d.sourceChanged != "" {
			d.Warnings[i].Message = fmt.Sprintf("%s, and the sweep looks for the rows the change brings in below it and reads them; "+
				"a row the target holds already, with the same key and %s, is not read again: only a reread loads a change to what another of its columns holds, so run with --reread if the change is one",
				d.sourceChanged, d.Watermark.Column.Name)
		}
	}
}

// adds are the names of the columns the run would add to the target.
func (d *Decision) adds() []string {
	var names []string
	for _, c := range d.Changes {
		if c.Change == engine.ChangeColumnAdded {
			names = append(names, c.Column)
		}
	}
	return names
}
