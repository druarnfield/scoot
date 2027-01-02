//go:build scoot_readsplit

package tablefunc

// This file is compiled only under the build tag scoot_readsplit: the
// build of the SSAS read floor that says where a read's time goes
// (internal/tools/ssasfloor/read). No release is built with it.

import "sync/atomic"

// At is the part the function's side of the one statement is in. A program
// that measures reads it from another goroutine and counts what it finds.
var At atomic.Uint32

func mark(part uint32) { At.Store(part) }
