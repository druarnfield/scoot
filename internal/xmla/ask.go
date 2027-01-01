package xmla

// RespXpress is the option bit of [MS-SSAS] 2.1.1 that asks for compressed
// responses.
const RespXpress byte = 0x10

// AskForCompression has every connection opened from now on ask for
// compressed responses on every record, from the first. For the measurement
// of ticket #550 alone: nothing of scoot calls it.
func AskForCompression() {
	captureOptions = func(*Conn) byte { return RespXpress }
}
