package main

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/testing/repository"
	tailwind "github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/collapse"
	"github.com/system-inc/cohere/internal/typescript_language/rules/tailwind/vendored"
)

// block and inline keep their rows. Each is a display static and a sizing root at once (fdeb9fb8f), and the bare
// class, which Tailwind compiles as the static, parses as the functional root too, whose registration refuses an
// empty value and leaves the row alone to answer it. The measurement keptRows runs is run here over that one shape,
// with the committed row, so a change that lets the registration answer it, or Lookup stop reading the row, fails
// here before a regeneration drops the row. The engine's half, that Tailwind compiles `block` and `inline`, is a
// fact of 4.3.3 this test states rather than asks, since a test reads no install outside this repository.
func TestBlockAndInlineKeepTheirRows(test *testing.T) {
	test.Parallel()
	system, loadError := tailwind.LoadDesignSystem(tailwind.LoadOptions{
		EntryPoint:          repository.Path(test, filepath.ToSlash(measuringTheme)),
		TailwindPackageRoot: vendored.TailwindPackageRootForTest(test),
	})
	if loadError != nil {
		test.Fatal(loadError)
	}
	table := tailwind.NewTable(system)
	for _, root := range []string{"block", "inline"} {
		if _, hasRow := table.Descriptors[root]; !hasRow {
			test.Errorf("%s has no row in baseDescriptors; the generator's measurement keeps it", root)
			continue
		}
		if routed, _ := routing(root); !routed {
			test.Errorf("%s is no longer routed to a registration, so this pin no longer measures anything", root)
		}
		measurement := measureRow(table, system, root, []string{root})
		if measurement.keepingShape != root {
			test.Errorf("the bare %s is answered by the registration as the row answers it (%+v), so the "+
				"generator would drop the row that answers it", root, measurement.shapes)
		}
	}
}
