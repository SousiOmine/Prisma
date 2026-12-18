// Command prisma is the command-line interface to Prisma's library folders.
// It uses the same internal packages as the desktop app and works without a
// running window.
package main

import (
	"os"

	"github.com/SousiOmine/Prisma/internal/cli"
)

// version is set at build time with -ldflags "-X main.version=<version>".
var version = "dev"

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, version))
}
