package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"time"

	"github.com/duckdb/duckdb-go/v2"
)

func colInfos() []duckdb.ColumnInfo {
	mk := func(t duckdb.Type) duckdb.TypeInfo { ti, _ := duckdb.NewTypeInfo(t); return ti }
	var cols []duckdb.ColumnInfo
	add := func(prefix string, n int, t duckdb.Type) {
		for i := 0; i < n; i++ {
			cols = append(cols, duckdb.ColumnInfo{Name: prefix + strconv.Itoa(i), T: mk(t)})
		}
	}
	add("s", nS, duckdb.TYPE_VARCHAR)
	add("f", nF, duckdb.TYPE_DOUBLE)
	add("i", nI, duckdb.TYPE_BIGINT)
	add("t", nT, duckdb.TYPE_TIMESTAMP)
	add("b", nB, duckdb.TYPE_BOOLEAN)
	return cols
}

// colAt returns the value of column c of r, or nil for NULL.
func colAt(r *Row, c int) any {
	if r.null(c) {
		return nil
	}
	switch {
	case c < nS:
		return r.S[c]
	case c < nS+nF:
		return r.F[c-nS]
	case c < nS+nF+nI:
		return r.I[c-nS-nF]
	case c < nS+nF+nI+nT:
		return time.UnixMicro(r.T[c-nS-nF-nI]).UTC()
	default:
		return r.B[c-nS-nF-nI-nT]
	}
}

type chunkSrc struct{ f *feed }

func (s *chunkSrc) ColumnInfos() []duckdb.ColumnInfo     { return colInfos() }
func (s *chunkSrc) Cardinality() *duckdb.CardinalityInfo { return nil }
func (s *chunkSrc) Init()                                {}
func (s *chunkSrc) FillChunk(ch duckdb.DataChunk) error {
	if *tid && !tidSeen[syscall.Gettid()] {
		tidSeen[syscall.Gettid()] = true
		fmt.Fprintf(os.Stderr, "FillChunk on thread %d (main goroutine thread at start: %d)\n", syscall.Gettid(), mainTid)
	}
	b, err := s.f.next()
	for k := range b {
		r := &b[k]
		for c := 0; c < nCols; c++ {
			var e error
			switch {
			case r.null(c):
				e = ch.SetValue(c, k, nil)
			case !*typed:
				e = ch.SetValue(c, k, colAt(r, c))
			case c < nS:
				e = duckdb.SetChunkValue(ch, c, k, r.S[c])
			case c < nS+nF:
				e = duckdb.SetChunkValue(ch, c, k, r.F[c-nS])
			case c < nS+nF+nI:
				e = duckdb.SetChunkValue(ch, c, k, r.I[c-nS-nF])
			case c < nS+nF+nI+nT:
				e = duckdb.SetChunkValue(ch, c, k, time.UnixMicro(r.T[c-nS-nF-nI]).UTC())
			default:
				e = duckdb.SetChunkValue(ch, c, k, r.B[c-nS-nF-nI-nT])
			}
			if e != nil {
				return e
			}
		}
	}
	if err != nil {
		return err
	}
	return ch.SetSize(len(b)) // 0 ends the function
}

type rowSrc struct {
	f   *feed
	cur []Row
	pos int
}

func (s *rowSrc) ColumnInfos() []duckdb.ColumnInfo     { return colInfos() }
func (s *rowSrc) Cardinality() *duckdb.CardinalityInfo { return nil }
func (s *rowSrc) Init()                                {}
func (s *rowSrc) FillRow(row duckdb.Row) (bool, error) {
	for s.pos >= len(s.cur) {
		b, err := s.f.next()
		if err != nil {
			return false, err
		}
		if b == nil {
			return false, nil
		}
		s.cur, s.pos = b, 0
	}
	r := &s.cur[s.pos]
	s.pos++
	for c := 0; c < nCols; c++ {
		if err := row.SetRowValue(c, colAt(r, c)); err != nil {
			return false, err
		}
	}
	return true, nil
}

func loadTableFunc(ctx context.Context, conn *sql.Conn, f *feed) error {
	var err error
	if *mech == "chunk" {
		err = duckdb.RegisterTableUDF(conn, "gen_rows", duckdb.ChunkTableFunction{
			BindArguments: func(map[string]any, ...any) (duckdb.ChunkTableSource, error) { return &chunkSrc{f}, nil },
		})
	} else {
		err = duckdb.RegisterTableUDF(conn, "gen_rows", duckdb.RowTableFunction{
			BindArguments: func(map[string]any, ...any) (duckdb.RowTableSource, error) { return &rowSrc{f: f}, nil },
		})
	}
	if err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "CREATE TABLE t AS SELECT * FROM gen_rows()")
	return err
}

var tidSeen = map[int]bool{}
