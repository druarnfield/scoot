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
	messageSeen = func(activity Activity, contentType string, _ byte) {
		switch {
		case contentType == typeXMLXpress && activity == ActivityStatement:
			compressedSeen.Add(1)
		case contentType == typeXMLXpress:
			otherCompressedSeen.Add(1)
		case activity == ActivityStatement:
			plainSeen.Add(1)
		default:
			otherPlainSeen.Add(1)
		}
	}
}

var compressedSeen, plainSeen, otherCompressedSeen, otherPlainSeen atomic.Int64

// MessagesSeen is how many replies to statements have come back compressed
// and how many not, since AskForCompression, and the same for every other
// message (the login's, the session's).
func MessagesSeen() (compressed, plain, otherCompressed, otherPlain int64) {
	return compressedSeen.Load(), plainSeen.Load(), otherCompressedSeen.Load(), otherPlainSeen.Load()
}
