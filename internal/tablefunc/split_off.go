//go:build !scoot_readsplit

package tablefunc

// A build without the tag scoot_readsplit, which is every released build,
// marks no part: this is empty, and the compiler leaves nothing of a call
// to it.

func mark(uint32) {}
