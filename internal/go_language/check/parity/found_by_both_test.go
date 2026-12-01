package parity

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/check/analysistest"
)

// Each case marked found by both is found by both, one of them under a `//line` directive, where it is placed in the
// file the directive names, as its finding is.
func TestRequireIdenticalPassesCasesFoundByBoth(test *testing.T) {
	test.Parallel()
	requireFailures(test, failuresOf(test, func(recording testing.TB) {
		RequireIdentical(recording, original, port, analysistest.TestData(), "found_by_both")
	}))
}

// Two sides that find nothing in a case agree, so the comparison alone would pass it, and the guard names it.
func TestRequireIdenticalFailsACaseFoundByNeither(test *testing.T) {
	test.Parallel()
	requireFailures(test, failuresOf(test, func(recording testing.TB) {
		RequireIdentical(recording, original, port, analysistest.TestData(), "found_by_both", "found_by_neither")
	}), "found_by_neither/found_by_neither.go:11 is marked found by both, and the original found 0 there, the port 0")
}

// A case in a module's file the load leaves out, as one tagged for a version or a target the load is not at, is found
// by neither, named after the module's pattern, as findings name its files.
func TestRequireIdenticalFailsACaseInAFileTheLoadLeavesOut(test *testing.T) {
	test.Parallel()
	requireFailures(test, failuresOf(test, func(recording testing.TB) {
		RequireIdentical(recording, original, port, analysistest.TestData(), "module_found_by_neither")
	}), "module_found_by_neither/excluded.go:5 is marked found by both, and the original found 0 there, the port 0")
}

// RequireIdenticalLeavingAlone compares as RequireIdentical does, so it names the same case.
func TestRequireIdenticalLeavingAloneFailsACaseFoundByNeither(test *testing.T) {
	test.Parallel()
	requireFailures(test, failuresOf(test, func(recording testing.TB) {
		RequireIdenticalLeavingAlone(recording, original, port, analysistest.TestData(), nil, "found_by_neither")
	}), "found_by_neither/found_by_neither.go:11 is marked found by both, and the original found 0 there, the port 0")
}

// A testdata that is itself a module lists its packages by import path, which names no folder of its own, so the
// guard reads the folders of the packages the load found.
func TestRequireIdenticalFailsACaseOfAPackageNamedByImportPath(test *testing.T) {
	test.Parallel()
	testdata := test.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/whole\n\ngo 1.22\n",
		filepath.Join("named", "named.go"): "package named\n\nfunc shared() {}\n\nfunc calls() {\n\tshared()\n}\n\n" +
			"// Found by both: no call at all.\nfunc uncalled() {}\n",
	}
	for name, content := range files {
		path := filepath.Join(testdata, name)
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(content), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	requireFailures(test, failuresOf(test, func(recording testing.TB) {
		RequireIdentical(recording, original, port, testdata, "example.com/whole/named")
	}), "named/named.go:9 is marked found by both, and the original found 0 there, the port 0")
}

// A marker that is no declaration's doc reaches past its own line, each shape as its rule says: a group of statements
// through the line before the next marker, a trailing comment the whole specification it ends, as an import's
// trailing comment reaches its import, and a doc a blank line splits from its function the whole function, a
// `//line` directive opening that doc moving it with the function. Each case's finding is on a line past the marker's
// own, so a reach cut to the marker's lines would name all four.
func TestRequireIdenticalReachesEachShapeOfMarker(test *testing.T) {
	test.Parallel()
	requireFailures(test, failuresOf(test, func(recording testing.TB) {
		RequireIdentical(recording, original, port, analysistest.TestData(), "found_by_both_reach")
	}))
}

// A marker among statements reaches no further than the line before the next marker, of any outcome, or its block's
// closing brace, so a call past either is no finding of its case.
func TestRequireIdenticalBoundsAMarkerAmongStatements(test *testing.T) {
	test.Parallel()
	requireFailures(test, failuresOf(test, func(recording testing.TB) {
		RequireIdentical(recording, original, port, analysistest.TestData(), "found_by_both_bounded")
	}),
		"found_by_both_bounded/found_by_both_bounded.go:8 is marked found by both, and the original found 0 there, "+
			"the port 0",
		"found_by_both_bounded/found_by_both_bounded.go:14 is marked found by both, and the original found 0 there, "+
			"the port 0",
	)
}

// RequireOnlyAdjudicated holds a differences fixture's cases marked found by both as RequireIdentical does, beside the
// records that judge every other finding there.
func TestRequireOnlyAdjudicatedFailsACaseFoundByNeither(test *testing.T) {
	test.Parallel()
	requireFailures(test, failuresOf(test, func(recording testing.TB) {
		RequireOnlyAdjudicated(recording, original, port, analysistest.TestData(), "adjudicated_found_by_neither")
	}), "adjudicated_found_by_neither/adjudicated_found_by_neither.go:12 is marked found by both, and the original "+
		"found 0 there, the port 0")
}
