package xmla

// rulingsOff makes both readers hand a number on without the rulings of the
// SSAS reader spec's section 6 (#581): negative zero keeps its sign, a NaN
// its bits, and the text reader reads a 4-byte real's printed digits as a
// double. It is for the differential test alone, which must be shown to fail
// without the rulings, and only a test file sets it (rulings_off_test.go):
// no key, flag or variable of the environment reaches it.
var rulingsOff bool
