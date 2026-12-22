// Package oracle is the only caller of the oracle_scanner extension's functions.
// It reads source metadata.
//
// It also holds scoot's own decoders of the bytes go-ora's raw sink hands
// over (Decoder), which nothing in the product uses yet: the Oracle read
// moves onto them with the cutover of the Go drivers spec #209, change 4.
package oracle
