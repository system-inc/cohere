package tailwind

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/lint/rules/tailwind/vendored"
	"github.com/system-inc/cohere/internal/testing/recorded"
	"github.com/system-inc/cohere/internal/testing/repository"
)

// oracleCopies are the copies of Tailwind oracle a test compares against (#f598zk0): the public theme's,
// generated on testdata/public_theme and run on every machine and on CI. A fixture named name.json has its
// public copy at name_public.json; the unsuffixed copies were captured on a consumer's theme, which cohere's
// tests no longer read (#5wj23dd).
//
// The public copies are regenerated from the repository root whenever the public theme changes, since
// every one of them records what that theme compiles to. Node has no tailwindcss of its own here, so the
// install is borrowed from R, any directory whose node_modules holds tailwindcss 4.3.3, which records
// nothing of its own in the output. A copy past 50 KB is kept as plain parts under 50 KB, as every
// recorded file is (#7nf1r8v): the generator's document is piped into tools/fixture_parts, which writes
// testdata/<name>/part_<n>.json and, given -check, writes nothing and fails unless the committed parts are
// what the document splits into now. oracleFixture joins them back:
//
//	R=/path/to/a/checkout/with/tailwindcss
//	P=internal/lint/rules/tailwind/collapse/testdata/public_theme/theme.css
//	D=internal/lint/rules/tailwind/collapse/testdata
//	T=internal/lint/rules/tailwind/tools
//	for w in wave1 wave2b wave2c wave3 wave4 wave5; do
//	    node $T/generate_functional/$w.mjs $P --resolve-root $R | go run ./$T/fixture_parts $D/${w}_fixtures_public
//	done
//	node $T/generate_descriptor_table/fixtures.mjs $P --resolve-root $R \
//	    | go run ./$T/fixture_parts $D/descriptor_fixtures_public
//	node $T/generate_descriptors/extract.mjs $P --json $TMPDIR/descriptor_table.json --resolve-root $R \
//	    --no-corpus > /dev/null
//	go run ./$T/fixture_parts $D/descriptor_table_public < $TMPDIR/descriptor_table.json
//	node $T/generate_descriptor_table/context.mjs $P --resolve-root $R > $D/descriptor_context_public.json
//	node $T/generate_utility/enumerate.mjs $P --resolve-root $R | go run ./$T/fixture_parts $D/utility_fixtures_public
//	node $T/generate_functional/enumerate.mjs $P --resolve-root $R > $D/functional_fixtures_public.json
//	go run ./command/cohere-dev exec -- go run ./$T/generate_readings -resolve-root $R
var oracleCopies = []struct {
	name   string
	suffix string
}{
	{name: "public", suffix: "_public"},
}

// forEachOracleCopy runs an oracle assertion once per copy, each as its own subtest, handing it the
// copy's fixture file name: base with the copy's suffix before its extension.
func forEachOracleCopy(test *testing.T, base string, run func(test *testing.T, fixtureName string)) {
	test.Helper()
	stem, isJson := strings.CutSuffix(base, ".json")
	if !isJson {
		test.Fatalf("%s is not a .json fixture", base)
	}
	for _, oracleCopy := range oracleCopies {
		test.Run(oracleCopy.name, func(test *testing.T) {
			test.Parallel()
			run(test, stem+oracleCopy.suffix+".json")
		})
	}
}

// oracleSibling is the copy of the oracle named base that belongs with fixtureName, the copy
// forEachOracleCopy handed a test: base_public.json for the public theme's, and base itself for a copy with
// no suffix. A test whose oracle is several files reads each through this, so its copies never mix.
func oracleSibling(test *testing.T, fixtureName, base string) string {
	test.Helper()
	stem, isJson := strings.CutSuffix(base, ".json")
	if !isJson {
		test.Fatalf("%s is not a .json fixture", base)
	}
	for _, oracleCopy := range oracleCopies {
		if oracleCopy.suffix != "" && strings.HasSuffix(fixtureName, oracleCopy.suffix+".json") {
			return stem + oracleCopy.suffix + ".json"
		}
	}
	return base
}

// oracleFixture is the document the fixture named name holds, kept as parts under testdata/<name less
// .json>/ and joined through recorded.Join as compact JSON. A part missing, a part past the count, or a part
// that does not continue the one before it fails the test naming the file; a fixture that is not there fails
// too, and nothing here skips.
func oracleFixture(test *testing.T, name string) []byte {
	test.Helper()
	stem, isJson := strings.CutSuffix(name, ".json")
	if !isJson {
		test.Fatalf("%s is not a .json fixture", name)
	}
	joined, joinError := recorded.Join(filepath.Join("testdata", stem))
	if joinError != nil {
		test.Fatalf("read fixture %s: %v", name, joinError)
	}
	return joined
}

// oracleLines is the lines of the fixture named name, a document `{"lines": [...]}` kept as parts as
// oracleFixture reads them: a capture of one record to a line, as the class list and signature oracles
// are, which were gzipped text before compressed fixtures left cohere (#7nf1r8v). A fixture with no lines
// fails the test.
func oracleLines(test *testing.T, name string) []string {
	test.Helper()
	var document struct {
		Lines []string `json:"lines"`
	}
	if decodeError := json.Unmarshal(oracleFixture(test, name), &document); decodeError != nil {
		test.Fatalf("decode fixture %s: %v", name, decodeError)
	}
	if len(document.Lines) == 0 {
		test.Fatalf("%s holds no lines", name)
	}
	return document.Lines
}

// oracleSystem is the design system an oracle was captured from, by the entry point its fixture
// recorded, over the vendored tailwindcss. The entry point is a path inside this repository, such as
// the public theme's, so it loads on any machine. Loading what the fixture names, rather than a system
// the test picks, is what keeps an oracle from being compared against a design system it never
// measured.
func oracleSystem(test *testing.T, entryPoint string) *LoadedDesignSystem {
	test.Helper()
	if entryPoint == "" {
		test.Fatal("the fixture records no entry point, so nothing says which design system it measured")
	}
	system, loadDesignSystemError := LoadDesignSystem(LoadOptions{
		EntryPoint:          repository.Path(test, entryPoint),
		TailwindPackageRoot: vendored.TailwindPackageRootForTest(test),
	})
	if loadDesignSystemError != nil {
		test.Fatalf("%s resolves, but its design system does not load: %v", entryPoint, loadDesignSystemError)
	}
	return system
}
