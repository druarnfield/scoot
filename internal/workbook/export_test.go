package workbook

// EncryptForTest encrypts a workbook's bytes under a password with the agile
// scheme, as the tests of this package do, for a test outside it.
func EncryptForTest(pkg []byte, password string) []byte {
	return makeAgile(pkg, password, agileOptions{pkgHash: "SHA512", pwHash: "SHA512", pkgBits: 256, pwBits: 256, spins: 1000})
}
