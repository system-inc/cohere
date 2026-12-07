package imports

import "testing"

// A nexus alias or a path through a nexus folder is a Nexus import, and a name that only holds the word is not.
func TestIsNexusImportSource(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]bool{
		"@nexus/source/errors/Assert":        true,
		"../../libraries/nexus/source/Thing": true,
		"@structure/source/nexusish/Thing":   false,
		"nexus":                              false,
	} {
		if got := IsNexusImportSource(source); got != want {
			test.Errorf("IsNexusImportSource(%q) = %v, want %v", source, got, want)
		}
	}
}
