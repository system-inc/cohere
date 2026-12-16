package imports

import (
	"slices"
	"testing"
)

// An alias is a `paths` key shaped `@name/*`, and its heading is its name in title case.
func TestHouseAliasesOfReadsOnlyAtNameKeys(test *testing.T) {
	test.Parallel()
	houseAliases := HouseAliasesOf([]string{
		"@structure/*", "@nexus-project/*", "@connected/*", "@/*", "~/*", "@scope/package/*", "@exact", "#x/*",
	})
	got := []string{}
	for _, alias := range houseAliases.aliases {
		got = append(got, alias.prefix+" "+alias.heading)
	}
	want := []string{"@structure/ Structure", "@nexus-project/ Nexus Project", "@connected/ Connected"}
	if !slices.Equal(got, want) {
		test.Errorf("HouseAliasesOf read %q, want %q", got, want)
	}
}

// Each import's heading comes from its specifier and the program's aliases: a declared alias heads its own imports, an
// undeclared one is Third-party, and a relative path is Local whatever folder it runs through.
func TestHouseAliasesHeadingOf(test *testing.T) {
	test.Parallel()
	houseAliases := HouseAliasesOf([]string{"@base/*", "@nexus/*", "@project/*", "@nexus-project/*", "@my-lib/*"})
	for source, want := range map[string]string{
		"node:fs":                         "Platform",
		"react-dom/client":                "Platform",
		"lodash":                          "Third-party",
		"@structure/source/Thing":         "Third-party",
		"@nexus/source/Thing":             "Nexus",
		"@nexus-project/source/Thing":     "Nexus Project",
		"@nexus-projects/x":               "Third-party",
		"@base/source/Thing":              "Base",
		"@basement/x":                     "Third-party",
		"@project/source/Thing":           "Project",
		"@my-lib/x":                       "My Lib",
		"./Thing":                         "Local",
		"../libraries/nexus/source/Thing": "Local",
		".":                               "Local",
	} {
		if got := houseAliases.HeadingOf(source); got != want {
			test.Errorf("HeadingOf(%q) = %q, want %q", source, got, want)
		}
	}

	if got := (HouseAliases{}).HeadingOf("@nexus/source/Thing"); got != "Third-party" {
		test.Errorf("with no paths, HeadingOf(@nexus/...) = %q, want Third-party", got)
	}
}

// The headings render in the fixed order, with any other alias after Project, those by name, and an alias whose
// name reads as a fixed heading adds no second one.
func TestHouseAliasesHeadingsPlacesOtherAliasesAfterProject(test *testing.T) {
	test.Parallel()
	got := HouseAliasesOf([]string{"@zeta/*", "@connected/*", "@project/*", "@local/*"}).Headings()
	want := []string{
		"Platform", "Third-party", "Nexus", "Base", "Structure", "Nexus Project", "Project",
		"Connected", "Zeta", "Local",
	}
	if !slices.Equal(got, want) {
		test.Errorf("Headings() = %q, want %q", got, want)
	}
}
