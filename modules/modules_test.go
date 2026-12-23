package modules

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/swarble/swarble/internal/module"
)

// Every module keeps to the contract: Swarble would refuse to start
// otherwise.
func TestModulesKeepToTheContract(t *testing.T) {
	list := New(nil)
	if err := module.Check(list); err != nil {
		t.Fatal(err)
	}
	for _, m := range list {
		if m.Description == "" {
			t.Errorf("the module %s has no description for Settings → Modules", m.ID)
		}
		// Its folder is named by its ID.
		if _, err := os.Stat(m.ID); err != nil {
			t.Errorf("the module %s has no folder %s here: %v", m.ID, m.ID, err)
		}
		// Its pages, if it has an API for them, are in web/src/modules/<ID>.
		if m.Routes != nil {
			if _, err := os.Stat(filepath.Join("..", "web", "src", "modules", m.ID)); err != nil {
				t.Errorf("the module %s has an API but no pages in web/src/modules/%s: %v", m.ID, m.ID, err)
			}
		}
	}
}
