//go:build !scoot_readsplit

package xmla

// A build without the tag scoot_readsplit, which is every released build,
// marks no part of a read and hears nothing of a reply: these are empty,
// and the compiler leaves nothing of a call to one.

func enter(Part) Part { return PartOther }

func leave(Part) {}

func heardRecord(first bool, data uint32) {}

func heardMessage(Activity, string) {}

func heardFrame(plain, token []byte) {}
