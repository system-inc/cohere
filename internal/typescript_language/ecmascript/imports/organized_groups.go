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
	"Base",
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

// IsNexusImportSource is the first test the organized rendering classifies an import by: a nexus alias, the
// product's nexus alias, or a path through a nexus directory, puts an import in the Nexus group ahead of every other
// test.
//
// `@nexus-project/` is the product's own nexus, which extends nexus with the product's modules and workers, so it is
// the house's own layer rather than a package from outside. Base's schema command writes both aliases under one Nexus
// header. The alias is matched with its slash so a package that merely shares the prefix, like `@nexus-projects/x`,
// stays Third-party.
func IsNexusImportSource(source string) bool {
	return strings.HasPrefix(source, "@nexus/") ||
		strings.HasPrefix(source, "@nexus-project/") ||
		strings.Contains(source, "/nexus/")
}

// IsBaseImportSource is the second test the organized rendering classifies an import by, asked right after
// IsNexusImportSource: a Base alias puts an import in the Base group, which renders just after Nexus because Base is
// the house's own framework built on Nexus rather than a package from outside.
//
// Only the alias counts, matched with its slash so a package that merely shares the prefix, like `@basement/x` or
// `@base-ui/react`, stays Third-party. A path through a `base` directory does not count, unlike the nexus test,
// because the word sits inside too many ordinary names (`database`, `codebase`) for a path rule to be safe.
func IsBaseImportSource(source string) bool {
	return strings.HasPrefix(source, "@base/")
}
