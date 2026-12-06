package imports

import "testing"

// A header the rendering writes reads back as its group, and a line that only looks like one reads as no header.
func TestOrganizedGroupHeaderReadsBackAsItsGroup(test *testing.T) {
	test.Parallel()
	for _, group := range OrganizedGroupOrder {
		read, isHeader := OrganizedGroupOfHeader("    " + OrganizedGroupHeader(group))
		if !isHeader || read != group {
			test.Errorf("the header of %q reads back as %q, a header %v", group, read, isHeader)
		}
	}
	for _, line := range []string{"// Dependencies", "// Depends - Nexus", "import { a } from 'b';"} {
		if read, isHeader := OrganizedGroupOfHeader(line); isHeader {
			test.Errorf("%q reads as the header of %q", line, read)
		}
	}
}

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
