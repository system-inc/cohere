package program

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// A file's types can rest on itself, on what it imports, however many files away, and on any file that reaches beyond
// its imports, whose own types can rest on others.
func TestWhichFilesSeeAFile(test *testing.T) {
	test.Parallel()
	imports := &OwnImports{Of: map[tspath.PathKey][]tspath.PathKey{
		"/far": {"/near"}, "/near": {"/fixed"}, "/fixed": {"/used"}, "/one": {"/two"}, "/two": {"/one"},
		"/global": {"/base"},
	}, Everywhere: []tspath.PathKey{"/global"}}
	for _, row := range []struct {
		files   []tspath.PathKey
		see     string
		isEvery bool
	}{
		{nil, "", false},
		{[]tspath.PathKey{"/fixed"}, "/far /fixed /near", false},
		{[]tspath.PathKey{"/far"}, "/far", false},
		{[]tspath.PathKey{"/one", "/far"}, "/far /one /two", false},
		{[]tspath.PathKey{"/global"}, "/global", true},
		{[]tspath.PathKey{"/base"}, "/base /global", true},
	} {
		see, isEvery := imports.ThatSee(row.files)
		var names []string
		for _, pathKey := range slices.Sorted(maps.Keys(see)) {
			names = append(names, string(pathKey))
		}
		if got := strings.Join(names, " "); got != row.see || isEvery != row.isEvery {
			test.Errorf("%v are seen by %q and every file %t, want %q and %t", row.files, got, isEvery, row.see,
				row.isEvery)
		}
	}
}
