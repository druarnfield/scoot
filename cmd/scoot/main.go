// Command scoot is the scoot CLI: the engine and its commands in one binary.
package main

import (
	"os"

	"github.com/druarnfield/scoot/internal/cli"
)

func main() {
	os.Exit(cli.Main())
}
