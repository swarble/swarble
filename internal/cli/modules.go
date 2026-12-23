package cli

import (
	"os"

	"github.com/swarble/swarble/internal/module"
	"github.com/swarble/swarble/modules"
)

// ModulesEnv turns the modules on, for those who work on them: Swarble is
// built with them, but they aren't shown to people yet. Without it, serve
// gives Swarble no module, and the web UI shows none of them: no Settings →
// Modules, no part of an agent's page, no tables built (see
// modules/README.md).
const ModulesEnv = "SWARBLE_MODULES"

// modulesFor returns the modules Swarble runs with, working through office:
// all of them if ModulesEnv is 1, else none.
func modulesFor(office module.Office) module.List {
	if os.Getenv(ModulesEnv) != "1" {
		return module.List{}
	}
	return modules.New(office)
}
