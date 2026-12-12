// Command dbqb is the CLI companion to DB Quick-Browser. It shares
// the desktop app's profiles (app.db), secrets store and safety
// guards; see internal/cli for the implementation. Pure Go — no
// Wails import, so it builds and runs headless.
package main

import (
	"os"

	"dbquickbrowser/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
