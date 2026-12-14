package settings_file

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/build_inputs"
)

// settingsFilePackage is this package's import path, where the listing's chains start.
const settingsFilePackage = "github.com/system-inc/cohere/internal/settings/settings_file"

// unlinkedPackages are the packages settings_file never links, directly or through another, each with why.
var unlinkedPackages = map[string]string{
	"github.com/system-inc/cohere/internal/settings/sets": "the sets' bytes, which settings_chain holds. Nearly " +
		"every package that names a settings file links this one, so with the sets here an edit to a set rebuilt 335 " +
		"of 483 test binaries, every Go rule's among them, and reran their tests (#12tv194)",
	"testing": "a test's package, which a package every reader of the settings links has no use for outside a test",
}

// settings_file links neither the sets nor testing, read from its own import graph: go list of the package, its
// inputs recorded so Go's test cache keys this result on every file the listing reads (#4p82x8d). A failure names the
// import chain that reaches the package, so the import to cut is the first link of it.
func TestSettingsFileLinksNeitherTheSetsNorTesting(test *testing.T) {
	test.Parallel()
	imports := map[string][]string{}
	for _, listed := range build_inputs.Listing(test, ".", []string{"ImportPath", "Imports"}, ".") {
		imports[listed.ImportPath] = listed.Imports
	}
	// The control: the listing names this package, so a chain that starts here is looked for at all.
	if _, isListed := imports[settingsFilePackage]; !isListed {
		test.Fatalf("go list names no %s, so nothing was checked", settingsFilePackage)
	}
	unlinked := make([]string, 0, len(unlinkedPackages))
	for unlinkedPackage := range unlinkedPackages {
		unlinked = append(unlinked, unlinkedPackage)
	}
	slices.Sort(unlinked)
	for _, unlinkedPackage := range unlinked {
		if chain := importChain(imports, settingsFilePackage, unlinkedPackage); chain != nil {
			test.Errorf("settings_file links %s, through %s; it never should, since that is %s", unlinkedPackage,
				strings.Join(chain, " -> "), unlinkedPackages[unlinkedPackage])
		}
	}
}

// importChain is the shortest chain of imports from one package to another, both ends included, or nil when from
// never reaches to.
func importChain(imports map[string][]string, from string, to string) []string {
	previous := map[string]string{from: ""}
	queue := []string{from}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current == to {
			chain := []string{}
			for step := to; step != ""; step = previous[step] {
				chain = append(chain, step)
			}
			slices.Reverse(chain)
			return chain
		}
		for _, imported := range imports[current] {
			if _, isSeen := previous[imported]; !isSeen {
				previous[imported] = current
				queue = append(queue, imported)
			}
		}
	}
	return nil
}
