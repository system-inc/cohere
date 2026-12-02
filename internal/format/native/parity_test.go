package native

import (
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/format/format_options"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
)

// TestEmptyTextAndNumericSeparatorsMatchTheFork holds inputs @system_adamic's JSON audit found cohere and
// Prettier 3.9.6 disagree on (#w6vtsrn), and their neighbours, to the fork's recorded answers: the same output,
// or a refusal on both sides.
//
// Empty or whitespace-only text is core.js's to answer, before any parser, in every language. A numeric
// separator is Babel's to judge, so the JSON cases run under both of JSON's parsers, json (probe.json) and
// json-stringify (package.json), well-formed separators beside malformed ones.
//
// Seven texts in nine languages and 28 separators under both parsers were 119 rows, and they were cut (#zs1tjbq)
// to the 11 below, the rows that catch mutants planted in native's normalization and routing and in the JSON
// parser behind it: 40 of them, each a flipped condition, an off-by-one, a dropped case or a wrong name or option
// behind a switch, every one run against every row. The set keeps, for each mutant it caught, two rows that catch
// it where the whole set had two, and its first row, its plainest case, and after the cut every mutant fails
// exactly the tests it failed before.
func TestEmptyTextAndNumericSeparatorsMatchTheFork(test *testing.T) {
	test.Parallel()
	inputs := []struct{ fileName, text string }{
		// Empty or whitespace-only, which formats to nothing, a byte order mark kept.
		{"probe.json", ""},
		{"probe.json", "\u00a0\u2028\ufeff"},
		{"probe.json", "\ufeff"},
		{"probe.json", "\ufeff\n"},
		{"package.json", "\u00a0\u2028\ufeff"},
		// Separators out of place, refused by Prettier: the first two are the audit's.
		{"probe.json", "[1_]\n"},
		{"probe.json", "[0x_1]\n"},
		{"probe.json", "[1._5]\n"},
		{"probe.json", "[.5_]\n"},
		// Well-formed, which Prettier accepts or refuses on its own terms; the recorded answer says which.
		{"package.json", "[1_0]\n"},
		{"package.json", "[.5_5]\n"},
	}

	options := format_options.Default()
	oracle := oracle_testing.Open(test, test.Name()).Formatter(options)
	formatter := Formatter{Options: options}
	compared, refusedByBoth := 0, 0
	for _, each := range inputs {
		expected := oracle.Format(each.fileName, each.text)
		actual, nativeError := formatter.Format(each.fileName, each.text)
		switch {
		case expected.Refused() && nativeError != nil:
			refusedByBoth++
		case expected.Refused():
			test.Errorf(
				"%s %q: the fork refuses it (%v) and Formatter printed %q",
				each.fileName,
				each.text,
				expected,
				actual,
			)
		case nativeError != nil:
			test.Errorf(
				"%s %q: the fork prints %v and Formatter refused: %v",
				each.fileName,
				each.text,
				expected,
				nativeError,
			)
		default:
			compared++
			if !expected.Is(actual) {
				test.Errorf("%s %q: Formatter printed %q, and %s", each.fileName, each.text, actual,
					expected.Against(actual))
			} else if again, againError := formatter.Format(each.fileName, actual); againError != nil ||
				again != actual {
				// Formatted output formats to itself, or every run rewrites what the last one wrote.
				test.Errorf("%s %q: formatted again, %q prints %q (%v)", each.fileName, each.text, actual, again,
					againError)
			}
		}
	}
	// Both answers must occur, so a side that refuses everything, or nothing, can't read as agreement.
	if compared == 0 || refusedByBoth == 0 {
		test.Errorf("%d compared and %d refused by both: one kind of answer is missing", compared, refusedByBoth)
	}
	test.Logf("%d inputs: %d printed alike, %d refused by both", len(inputs), compared, refusedByBoth)
}

// TestModuleAndCommonJsTypeScriptMatchTheFork holds `.mts` and `.cts` to the fork's recorded answer for the
// same text under the same name (#9v2x63d). Prettier gives both its typescript parser, and typescript-estree
// parses them without JSX, so the `<number>a` cast reads as a cast; upstream's /\.ts$/ misses both names, so
// the arrow's lone type parameter keeps its `<T,>`. `.ts` is the control that drops the comma, and `.tsx` the
// one that refuses the cast, on both sides. A printer must be registered for every way a file reaches one:
// its own parse (Register), the program's tree (RegisterParsed) and an embed that names it (RegisterDoc).
func TestModuleAndCommonJsTypeScriptMatchTheFork(test *testing.T) {
	test.Parallel()
	text := "import  {join}  from \"node:path\"\nconst a  =   1\nconst b = <number>a\n" +
		"const identity = <T>(value: T) => value\nexport default join(String(b), String(identity(a)))\n"
	options := format_options.Default()
	oracle := oracle_testing.Open(test, test.Name()).Formatter(options)
	formatter := Formatter{Options: options}
	printed := map[string]string{}
	for _, fileName := range []string{"probe.ts", "probe.mts", "probe.cts", "probe.tsx"} {
		expected := oracle.Format(fileName, text)
		actual, nativeError := formatter.Format(fileName, text)
		if fileName == "probe.tsx" {
			if !expected.Refused() || nativeError == nil {
				test.Errorf("%s: want the cast refused under JSX by both, the fork answered %v and Formatter %v",
					fileName, expected, nativeError)
			}
			continue
		}
		if expected.Refused() {
			test.Fatalf("%s: the fork refused it: %v", fileName, expected)
		}
		if nativeError != nil || !expected.Is(actual) {
			test.Errorf("%s: Formatter printed %q (%v), and %s", fileName, actual, nativeError,
				expected.Against(actual))
		} else if again, againError := formatter.Format(fileName, actual); againError != nil || again != actual {
			// Formatted output formats to itself, or every run rewrites what the last one wrote.
			test.Errorf("%s: formatted again, %q prints %q (%v)", fileName, actual, again, againError)
		}
		printed[fileName] = actual

		fromTree, treeError := formatter.FormatParsed(fileName, text, estree.ParseSourceFile(fileName, text))
		if treeError != nil || !expected.Is(fromTree) {
			test.Errorf("%s: from the program's tree, Formatter printed %q (%v), and %s",
				fileName, fromTree, treeError, expected.Against(fromTree))
		}
		// Without these two the tree is parsed again and the embed formatted as text, which print the same,
		// so their presence is asked of the registry.
		extension := filepath.Ext(fileName)
		mutex.RLock()
		_, takesTree := parsedPrinters[extension]
		_, embeds := docPrinters[extension]
		mutex.RUnlock()
		if !takesTree || !embeds {
			test.Errorf("%s: takes a tree %v, embeds as a doc %v, want both", fileName, takesTree, embeds)
		}
	}
	if printed["probe.mts"] == printed["probe.ts"] || printed["probe.cts"] == printed["probe.ts"] {
		test.Errorf("`.mts` or `.cts` printed as `.ts` does, so the name never reached the printer: %q", printed)
	}
}
