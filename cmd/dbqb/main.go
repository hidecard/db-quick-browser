// Command dbqb is the deprecated alias of dbes, the CLI companion to
// Database Engineering Studio (formerly DB Quick-Browser). It is kept
// for one release cycle so existing scripts keep working; new use
// should call dbes. Both share the desktop app's profiles (app.db),
// secrets store and safety guards; see internal/cli.
package main

import (
	"os"

	"dbquickbrowser/internal/cli"
)

func main() {
	os.Exit(cli.RunAs("dbqb", os.Args[1:], os.Stdout, os.Stderr))
}
