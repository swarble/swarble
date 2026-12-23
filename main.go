// Swarble is an office where people and AI agents work together: one server
// that a company runs on a computer of its own (a VPS, or a Mac in the
// office). Its people sign in, start agents from templates, give them tasks,
// and keep what they make. Everything stays in one data folder there.
//
// This file is the swarble command's entry: it carries the web UI and the
// agent templates, and internal/cli runs the command (`swarble help` lists
// them; `swarble serve` runs the server).
package main

import (
	"embed"
	"io/fs"
	"os"

	"github.com/swarble/swarble/internal/cli"
)

// webDist is the web UI, built from web/ by `make` (npm run build). Before
// the first build it holds only a .gitkeep, and the UI says how to build it.
//
//go:embed all:web/dist
var webDist embed.FS

// templates are the agent templates: a folder each (see models.Template).
//
//go:embed templates
var templates embed.FS

// version is Swarble's version, set when a release is built:
// go build -ldflags "-X main.version=v0.1.0".
var version = "dev"

func main() {
	ui, err := fs.Sub(webDist, "web/dist")
	if err != nil {
		panic(err)
	}
	tmpl, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	os.Exit(cli.Main(cli.Build{Version: version, UI: ui, Templates: tmpl}, os.Args[1:]))
}
