package imports

import "testing"

// A nexus alias, the product's nexus alias, or a path through a nexus folder is a Nexus import, and a name that only
// holds the word is not. A package that shares the product alias's prefix without its slash stays outside.
func TestIsNexusImportSource(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]bool{
		"@nexus/source/errors/Assert":        true,
		"@nexus-project/source/api/Thing":    true,
		"../../libraries/nexus/source/Thing": true,
		"@structure/source/nexusish/Thing":   false,
		"@nexus-projects/x":                  false,
		"nexus":                              false,
	} {
		if got := IsNexusImportSource(source); got != want {
			test.Errorf("IsNexusImportSource(%q) = %v, want %v", source, got, want)
		}
	}
}
