package source_name

import (
	"slices"
	"strings"
)

// TestsRoutes are the folders named `tests` that Next serves as routes, each by its path from the project root,
// `/app/(main-layout)/tests`: a `tests` folder below a Next project's app directory, outside every private folder,
// that holds a `page` or a `route` (next_js.TestsRoutes). Such a folder is product, whole, so
// test_material.IsInTestsFolder reads it as none. A program's set is built once from its file list
// (rule.TestsRoutesOf), the driver's folder check builds its own from the walk's listing, and nil is a project with
// none.
type TestsRoutes map[string]bool

// KeyFact is the set as one fact of the findings cache's key: its paths from the root, sorted, each closed by a byte no
// path holds, after a name. An empty set still writes the name, so a set of none and a key that left the set out are
// never alike, and a path from the root reads the same wherever the checkout sits (#cqzwpnc).
func (routes TestsRoutes) KeyFact() string {
	paths := make([]string, 0, len(routes))
	for folder := range routes {
		paths = append(paths, folder)
	}
	slices.Sort(paths)
	var fact strings.Builder
	fact.WriteString("tests-routes=")
	for _, folder := range paths {
		fact.WriteString(folder)
		fact.WriteByte(0)
	}
	return fact.String()
}
