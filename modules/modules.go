// Package modules lists Swarble's modules: features that each live in a
// folder here, with their pages in web/src/modules/, and that a company
// turns on in Settings → Modules. internal/module is the contract they keep
// to, and README.md here says how to write one.
//
// To add a module, make its folder beside projects/, add it to New, and
// add its pages to web/src/modules/index.ts.
package modules

import (
	"github.com/swarble/swarble/internal/module"
	"github.com/swarble/swarble/modules/projects"
)

// New returns the modules Swarble has, in the order they show, each
// working with Swarble through office.
func New(office module.Office) module.List {
	return module.List{
		projects.New(office),
	}
}
