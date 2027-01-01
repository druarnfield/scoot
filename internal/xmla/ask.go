package xmla

import "sync/atomic"

// RespXpress is the option bit of [MS-SSAS] 2.1.1 that asks for compressed
// responses.
const RespXpress byte = 0x10

// AskForCompression has every connection opened from now on ask for
// compressed responses on every record, from the first. For the measurement
// of ticket #550 alone: nothing of scoot calls it.
func AskForCompression() {
	captureOptions = func(*Conn) byte { return RespXpress }
	messageSeen = func(_ Activity, contentType string, _ byte) {
		if contentType == typeXMLXpress {
			compressedSeen.Add(1)
		} else {
			plainSeen.Add(1)
		}
	}
}

var compressedSeen, plainSeen atomic.Int64

// MessagesSeen is how many messages have come back compressed and how many
// not, since AskForCompression.
func MessagesSeen() (compressed, plain int64) { return compressedSeen.Load(), plainSeen.Load() }
