// Command dbes is the CLI companion to Database Engineering Studio
// (formerly DB Quick-Browser). It shares the desktop app's profiles
// (app.db), secrets store and safety guards; see internal/cli for the
// implementation. Pure Go — no Wails import, so it builds and runs
// headless. The old name dbqb (cmd/dbqb) is kept as a deprecated alias
// for one release cycle so existing scripts keep working.
package main

import (
	"os"

	"dbquickbrowser/internal/cli"
)

func main() {
	os.Exit(cli.RunAs("dbes", os.Args[1:], os.Stdout, os.Stderr))
}
