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

// Only the Base alias is a Base import. A package that shares the prefix without its slash stays outside, and so does
// a path through a folder named base or one whose name holds the word.
func TestIsBaseImportSource(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]bool{
		"@base/source/BaseThing": true,
		"@basement/x":            false,
		"@base-ui/react":         false,
		"../base/thing":          false,
		"../database/x":          false,
		"base":                   false,
	} {
		if got := IsBaseImportSource(source); got != want {
			test.Errorf("IsBaseImportSource(%q) = %v, want %v", source, got, want)
		}
	}
}
