package imports

import "testing"

// Only the nexus alias is a Nexus import. The product's nexus alias has its own heading, a path through a nexus folder
// is a neighbour, and a name that only holds the word, or shares the alias's prefix without its slash, stays outside.
func TestIsNexusImportSource(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]bool{
		"@nexus/source/errors/Assert":        true,
		"@nexus-project/source/api/Thing":    false,
		"../../libraries/nexus/source/Thing": false,
		"@structure/source/nexusish/Thing":   false,
		"@nexus-projects/x":                  false,
		"nexus":                              false,
	} {
		if got := IsNexusImportSource(source); got != want {
			test.Errorf("IsNexusImportSource(%q) = %v, want %v", source, got, want)
		}
	}
}

// The platform list is closed: Node in both spellings, Cloudflare's runtime and its types, and React, React DOM and
// Next with their subpaths. A package that only begins with one of those names is Third-party.
func TestIsPlatformImportSource(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]bool{
		"node:path":                              true,
		"fs":                                     true,
		"fs/promises":                            true,
		"cloudflare:workers":                     true,
		"@cloudflare/workers-types":              true,
		"@cloudflare/workers-types/experimental": true,
		"react":                                  true,
		"react/jsx-runtime":                      true,
		"react-dom":                              true,
		"react-dom/client":                       true,
		"next":                                   true,
		"next/server":                            true,
		"@cloudflare/containers":                 false,
		"next-intl":                              false,
		"reactive":                               false,
		"lodash":                                 false,
		"fsevents":                               false,
	} {
		if got := IsPlatformImportSource(source); got != want {
			test.Errorf("IsPlatformImportSource(%q) = %v, want %v", source, got, want)
		}
	}
}

// Case folds first and bytes break a tie, uppercase first.
func TestCompareCaseFolded(test *testing.T) {
	test.Parallel()
	ordered := []string{"alpha", "Beta", "beta", "gamma"}
	for index := 1; index < len(ordered); index++ {
		if CompareCaseFolded(ordered[index-1], ordered[index]) >= 0 {
			test.Errorf("CompareCaseFolded(%q, %q) is not negative", ordered[index-1], ordered[index])
		}
	}
	if CompareCaseFolded("same", "same") != 0 {
		test.Error("CompareCaseFolded of one name is not zero")
	}
}
