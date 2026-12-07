package imports

import (
	"strings"
)

// OrganizedGroupOrder is the canonical sequence of import groups structure/consistency-require-organized-imports
// renders, and it is the whole specification of that rule's ordering: a file is organized when its imports appear
// in this order, under these headers.
//
// Copied from `groups` in the original rather than reasoned about. The sequence is not alphabetical
// and not derivable; it is a reading order somebody chose, running from what the file is configured
// by, through what it borrows, to what it draws with.
var OrganizedGroupOrder = []string{
	"Project",
	"Node",
	"Frameworks",
	"Third-party",
	"Nexus",
	"Appearance",
	"Theme",
	"Localization",
	"Types",
	"Constants",
	"Providers",
	"Context",
	"Services",
	"Data",
	"Shared State",
	"APIs",
	"Hooks",
	"Layouts",
	"Components",
	"Local Components",
	"Animations",
	"Assets",
	"Utilities",
}

// organizedGroupHeaderPrefix opens the line comment above every group in the organized rendering.
const organizedGroupHeaderPrefix = "// Dependencies - "

// OrganizedGroupHeader is the line comment that opens one group in the organized rendering.
func OrganizedGroupHeader(group string) string {
	return organizedGroupHeaderPrefix + group
}

// IsNexusImportSource is the first test the organized rendering classifies an import by: a nexus alias, or a path
// through a nexus directory, puts an import in the Nexus group ahead of every other test.
func IsNexusImportSource(source string) bool {
	return strings.HasPrefix(source, "@nexus/") || strings.Contains(source, "/nexus/")
}
