package integrations

import (
	"slices"
	"strings"
	"testing"
)

func TestKindsByName(t *testing.T) {
	var names []string
	for _, k := range KindsIn("en") {
		names = append(names, strings.ToLower(k.Name))
	}
	if len(names) != len(Kinds) || !slices.IsSorted(names) {
		t.Errorf("the kinds aren't by name: %q", names)
	}
}
