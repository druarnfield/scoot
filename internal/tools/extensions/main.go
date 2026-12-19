// Command extensions installs the DuckDB extensions named in the lock that is
// compiled into the engine. It runs when the image is built, and to fill the
// directory the tests load from; scoot itself never installs anything.
//
// It embeds the same DuckDB as the engine, which is what makes the result
// loadable: DuckDB accepts a community-signed extension only from a directory
// its own INSTALL wrote (ADR 0007, "Extensions are installed when the image
// is built"). A plain download of the same files is refused.
//
// Usage:
//
//	extensions install <directory>   install from the community repository,
//	                                 then check every file against the lock
//	extensions check <directory>     only check the files against the lock
//
// Either way a file whose SHA-256 is not the lock's is an error.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/druarnfield/scoot/internal/duck"
	"github.com/druarnfield/scoot/internal/engine"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: extensions install|check <directory>")
		os.Exit(2)
	}
	ctx := context.Background()
	dir, exts := os.Args[2], engine.Extensions()

	var err error
	switch os.Args[1] {
	case "install":
		err = duck.Install(ctx, dir, exts)
	case "check":
		err = duck.CheckFiles(ctx, dir, exts)
	default:
		err = fmt.Errorf("unknown command %q; usage: extensions install|check <directory>", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, ext := range exts {
		fmt.Printf("%s %s %s\n", ext.Name, ext.Version, ext.SHA256)
	}
}
