package fileread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/druarnfield/scoot/internal/numtext"
)

// The start of a CSV data file's text, read on one goroutine before the
// rest is cut into ranges: the lines skip_rows passes over, then the first
// record, which is the header where the file has one.

// start reads the start of one data file's text.
type start struct {
	ctx    context.Context
	in     io.Reader
	tokens tokenizer

	// buf[pos:] is read and not yet passed over, and passed how many bytes
	// of the text are before buf. end is why no more is read.
	buf    []byte
	pos    int
	passed int64
	end    error
	// skipped says the lines above the first record are passed over.
	skipped bool
	// next is where in buf the line after the first record starts.
	next int
}

const startBytes = 64 << 10

// errNoRecord is a file that holds no record.
var errNoRecord = errors.New("the file holds no record")

// read is how many bytes of the text were read.
func (s *start) read() int64 { return s.passed + int64(len(s.buf)) }

// more reads on, keeping what is not yet passed over.
func (s *start) more() error {
	if s.ctx.Err() != nil {
		return context.Cause(s.ctx)
	}
	kept := s.buf[s.pos:]
	if s.pos == 0 && len(kept) == cap(kept) {
		kept = append(make([]byte, 0, max(startBytes, 2*len(kept))), kept...)
	} else {
		kept = s.buf[:copy(s.buf[:cap(s.buf)], kept)]
	}
	s.passed += int64(s.pos)
	s.pos = 0
	n, err := s.in.Read(kept[len(kept):cap(kept)])
	s.buf, s.end = kept[:len(kept)+n], err
	return nil
}

// ending is what follows the text read so far.
func (s *start) ending() ending {
	switch {
	case s.end == io.EOF:
		return ending{kind: final}
	case s.end != nil:
		return ending{kind: faulted, fault: textFault(s.end)}
	case len(s.buf)-s.pos > maxRecord:
		return ending{kind: overlong}
	}
	return ending{kind: unfinished}
}

// textFault words why a file's text could not be read to its end: what is
// wrong with the record it ends in, or with the file.
func textFault(err error) error {
	var encoding errEncoding
	switch {
	case errors.As(err, new(errDamaged)):
		return err
	case errors.As(err, &encoding):
		return malformed(encoding)
	}
	return fmt.Errorf("could not be read: %w", pathless(err))
}

// fault is the failure of a file by what is wrong with part of its start.
func (s *start) fault(err error) error {
	where := "record 1"
	switch {
	case !s.skipped && s.tokens.noHeader:
		where = "a line above its first record"
	case !s.skipped:
		where = "a line above its header"
	case !s.tokens.noHeader:
		where = "its header"
	}
	return located(where, err)
}

// located is the failure of a file by what is wrong with a part of it. An
// error that is of the whole file is given as it is.
func located(where string, err error) error {
	if errors.As(err, new(malformed)) || errors.As(err, new(errTooLong)) {
		return fmt.Errorf("could not be read: %s %w", where, err)
	}
	return err
}

// skip passes over lines, which are not records: a quote in one is a
// character like any other.
func (s *start) skip(lines int) error {
	for line := range lines {
		for {
			rest := s.buf[s.pos:]
			to := bytes.IndexAny(rest, "\r\n")
			if s.end == nil && (to < 0 || to+1 == len(rest)) {
				// The line, or its line break, does not end in what is read.
				if len(rest) > maxRecord {
					return s.fault(malformed(fmt.Sprintf("holds more than %s, and a line may hold %s at most", numtext.Count(maxRecord, "byte"), numtext.Grouped(maxRecord))))
				}
				if err := s.more(); err != nil {
					return err
				}
				continue
			}
			if to < 0 {
				switch {
				case s.end != io.EOF:
					return s.fault(textFault(s.end))
				case len(rest) == 0 && (line > 0 || s.read() > 0):
					return fmt.Errorf("could not be read: it has %s, and skip_rows passes over %d", numtext.Count(int64(line), "line"), lines)
				}
				s.pos = len(s.buf)
				break
			}
			size, err := s.tokens.lineBreak(rest, to, s.ending())
			if err != nil {
				return s.fault(err)
			}
			s.pos += to + size
			break
		}
	}
	s.skipped = true
	return nil
}

// first reads the first record, which is the header where the file has one,
// or errNoRecord. It starts at buf[pos], and the line after it at buf[next].
func (s *start) first() ([]field, error) {
	for {
		if s.pos == len(s.buf) && s.end != nil {
			if s.end != io.EOF {
				return nil, s.fault(textFault(s.end))
			}
			return nil, errNoRecord
		}
		next, blank, err := s.tokens.record(s.buf, s.pos, s.ending())
		switch {
		case err == errMore:
			if err := s.more(); err != nil {
				return nil, err
			}
			continue
		case err != nil:
			return nil, s.fault(err)
		case blank:
			s.pos = next
			continue
		}
		s.next = next
		fields := make([]field, len(s.tokens.tokens))
		for i, f := range s.tokens.tokens {
			fields[i] = field{text: string(s.tokens.value(s.buf, f)), empty: f.empty()}
		}
		return fields, nil
	}
}
