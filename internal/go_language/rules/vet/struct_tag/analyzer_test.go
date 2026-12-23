package struct_tag

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis/passes/structtag"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
	"github.com/system-inc/cohere/internal/go_language/check/parity"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// x/tools' own fixtures for structtag, a and the a/b it imports, copied unchanged into testdata/src, hold the port to
// every want the original expects, and to nothing more.
func TestPortMatchesUpstreamWants(test *testing.T) {
	test.Parallel()
	parity.RequireUpstreamWants(test, Analyzer, analysistest.TestData(), "a")
}

// Over x/tools' fixtures and parity's, the second holding every branch of the judgment and the shapes most likely to
// differ, the original and the port find the same findings, each the same in every field: embedding through aliases,
// generics, pointers, other files, other packages and a dot import, struct types in functions, closures and
// constraints, a package under encoding/ and one that only looks it. The port differs from the original nowhere, so
// there is no differences fixture.
//
// No finding depends on the order the loader gives a package's files: each struct remembers only the names its own
// fields claim, in the order the struct declares them, wherever the embedded types are declared.
func TestPortMatchesOriginalFindingForFinding(test *testing.T) {
	test.Parallel()
	parity.RequireIdentical(
		test, structtag.Analyzer, Analyzer, analysistest.TestData(),
		"a", "parity", "parity/inner", "sibling", "encoding/skipped", "encodingish/kept",
	)
}

// Every repeat names one place, and says so with the one position its message was written from (rule.NamedPlace), so
// the engine knows the file where the path in the message, relative to the repeating field's directory, can't tell it.
func TestARepeatSaysThePlaceItsMessageNames(test *testing.T) {
	test.Parallel()
	repeats := 0
	for _, result := range analysistest.Run(test, analysistest.TestData(), Analyzer, "a") {
		for _, diagnostic := range result.Diagnostics {
			_, also, isRepeat := strings.Cut(diagnostic.Message, " also at ")
			if !isRepeat {
				if len(diagnostic.Related) != 0 {
					test.Errorf("%q names no place and says %d", diagnostic.Message, len(diagnostic.Related))
				}
				continue
			}
			repeats++
			if len(diagnostic.Related) != 1 || !rule.IsNamedPlace(diagnostic.Related[0]) {
				test.Errorf("%q says %+v, want the one place it names", diagnostic.Message, diagnostic.Related)
				continue
			}
			named := result.Pass.Fset.Position(diagnostic.Related[0].Pos)
			said := fmt.Sprintf("%s:%d", filepath.Base(named.Filename), named.Line)
			if filepath.Base(filepath.FromSlash(also)) != said {
				test.Errorf("%q says its place is %s", diagnostic.Message, said)
			}
		}
	}
	if repeats == 0 {
		test.Fatal("the fixture repeats no tag, so nothing was checked")
	}
}
