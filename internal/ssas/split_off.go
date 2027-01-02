//go:build !scoot_readsplit

package ssas

// A build without the tag scoot_readsplit, which is every released build,
// marks no part of a read: these are empty, and the compiler leaves nothing
// of a call to one.

func markReading() {}

func markFilling() {}

func markHanding() {}

func markEnded() {}
