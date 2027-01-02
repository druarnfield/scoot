//go:build scoot_readsplit

package ssas

// This file is compiled only under the build tag scoot_readsplit: the
// build of the SSAS read floor that says where a read's time goes
// (internal/tools/ssasfloor/read). No release is built with it.

import "github.com/druarnfield/scoot/internal/xmla"

// markReading is before a row is read from the reply, and markFilling after.
func markReading() { xmla.At.Store(uint32(xmla.PartXML)) }

func markFilling() { xmla.At.Store(uint32(PartBatch)) }

// markHanding is when the reader returns its batch.
func markHanding() { xmla.At.Store(uint32(PartHanding)) }

// markEnded is when the DuckDB statement has ended.
func markEnded() { xmla.At.Store(uint32(xmla.PartOther)) }
