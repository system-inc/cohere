package check

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// walkGraph is the packages of imports, each by ID with the IDs it imports, every import listed too. A package's path
// is what comes before its ID's space, as a test variant's is.
func walkGraph(imports map[string][]string) map[string]*packages.Package {
	graph := map[string]*packages.Package{}
	for identifier := range imports {
		path, _, _ := strings.Cut(identifier, " ")
		graph[identifier] = &packages.Package{ID: identifier, PkgPath: path, Imports: map[string]*packages.Package{}}
	}
	for identifier, imported := range imports {
		for _, each := range imported {
			graph[identifier].Imports[each] = graph[each]
		}
	}
	return graph
}

// The walk (untouchedOf) visits every package whose import closure holds what changed, at any depth and whatever it
// read there, and leaves every other untouched. a changed: b imports it, c imports b, and d and e both import c, so
// each is visited, e asked after d has met c's answer. f imports g, which nothing changed, h imports nothing, and
// above imports h. leaf's test variant changed and leaf did not, so reader, which imports leaf, is untouched, and
// variantReader, which imports the variant, is visited. Asking a package's direct imports alone leaves c, d and e
// untouched, keeping c's answer false once it is found to hold a leaves e so, and asking by path visits reader.
func TestTheWalkVisitsWhatImportsWhatChanged(test *testing.T) {
	test.Parallel()

	graph := walkGraph(map[string][]string{
		"a": nil, "b": {"a"}, "c": {"b"}, "d": {"c"}, "e": {"c"}, "f": {"g"}, "g": nil, "h": nil, "above": {"h"},
		"leaf": nil, "leaf [leaf.test]": nil, "reader": {"leaf"}, "variantReader": {"leaf [leaf.test]"},
	})
	changed := map[*packages.Package]bool{graph["a"]: true, graph["leaf [leaf.test]"]: true}
	var candidates []*packages.Package
	for _, identifier := range []string{
		"d", "e", "c", "b", "f", "g", "h", "above", "leaf", "reader", "variantReader",
	} {
		candidates = append(candidates, graph[identifier])
	}
	var untouched []string
	for each := range untouchedOf(candidates, changed) {
		untouched = append(untouched, each.ID)
	}
	slices.Sort(untouched)
	if want := []string{"above", "f", "g", "h", "leaf", "reader"}; !slices.Equal(untouched, want) {
		test.Errorf("the walk left %v untouched, want %v", untouched, want)
	}
}
