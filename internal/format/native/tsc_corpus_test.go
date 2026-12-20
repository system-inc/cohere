package native

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/estree"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/format/printing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// TestUpdateTargetsAndTopLevelAwaitMatchTheFork holds inputs stage 1's tsprinter found cohere and Prettier 3.9.6
// disagree on over tsc's conformance corpus (#0yhe787), and their neighbours, to the fork's recorded answers: the
// same output, or a refusal on both sides.
//
// Two families. An update of something that cannot be assigned, `1++`, which typescript-estree's syntax check
// refuses and TypeScript's parser accepts; its neighbours are the targets that can be assigned, which must still
// print. And `await (x)` in a file with no import or export, which Prettier reads as a module and so as an await
// operator; its neighbours are the files where it stays a call, one that only commonjs reads and one where the
// await is inside a function that is not async.
//
// Each input is also formatted from a tree parsed with TypeScript's own module detection, the tree the fix
// pass's guard hands the formatter, and must print the same: the handed tree must not bring the call back.
//
// The corpus's 29 and 32 neighbours, as ts and as tsx, were 94 rows, and they were cut (#zs1tjbq) to the 13
// below, the rows that catch mutants planted in native's routing and in the estree conversion behind it: 40 of
// them, each a flipped condition, an off-by-one, a dropped case or a wrong name or option behind a switch, every
// one run against every row. The set keeps, for each mutant it caught, two rows that catch it where the whole set
// had two, and its first row, its plainest case, and after the cut every mutant fails exactly the tests it failed
// before.
func TestUpdateTargetsAndTopLevelAwaitMatchTheFork(test *testing.T) {
	test.Parallel()
	rows := []struct{ fileName, source string }{
		// The corpus's, as stage 1 pinned them (tsc-upstream-differences.json at adamic eb3750d1).
		{"probe.ts", "!!await (((((((p)))))))"},
		{"probe.ts", "++(1)"},
		{"probe.ts", "--(1)"},
		// Targets that can be assigned, which must still print.
		{"probe.ts", "(x)++;"},
		{"probe.ts", "((x))--;"},
		{"probe.ts", "x!++;"},
		{"probe.tsx", "x!++;"},
		{"probe.tsx", "(<any>x)++;"},
		// A target that cannot, beyond the corpus's.
		{"probe.ts", "a?.b++;"},
		{"probe.tsx", "a?.b++;"},
		// The await family's neighbours.
		{"probe.ts", "await(x);"},
		{"probe.ts", "await;"},
		{"probe.tsx", "await;"},
	}
	options := format_testing.StandardForPrinterTests()
	oracle := oracle_testing.Open(test, test.Name()).Formatter(options)
	formatter := Formatter{Options: options}
	compared, refusedByBoth, refusedAsUpdates := 0, 0, 0
	for _, row := range rows {
		text := row.source
		if !strings.HasSuffix(text, ";") && !strings.HasSuffix(text, "}") {
			text += ";"
		}
		text += "\n"
		expected := oracle.Format(row.fileName, text)
		actual, nativeError := formatter.Format(row.fileName, text)
		switch {
		case expected.Refused() && nativeError != nil:
			refusedByBoth++
			// The refusal must read as a file that does not parse, which the format phase skips, and not as a
			// broken formatter.
			if strings.Contains(*expected.Error, "Invalid left-hand side expression in unary operation") {
				refusedAsUpdates++
				if !printing.IsSyntax(nativeError) {
					test.Errorf("%s %q: refused, but not as syntax: %v", row.fileName, text, nativeError)
				}
			}
		case expected.Refused():
			test.Errorf(
				"%s %q: the fork refuses it (%v) and Formatter printed %q",
				row.fileName,
				text,
				expected,
				actual,
			)
		case nativeError != nil:
			test.Errorf(
				"%s %q: the fork prints %v and Formatter refused: %v",
				row.fileName,
				text,
				expected,
				nativeError,
			)
		default:
			compared++
			if !expected.Is(actual) {
				test.Errorf("%s %q: Formatter printed %q, and %s", row.fileName, text, actual, expected.Against(actual))
			} else if again, againError := formatter.Format(row.fileName, actual); againError != nil ||
				again != actual {
				// Formatted output formats to itself, or every run rewrites what the last one wrote.
				test.Errorf("%s %q: formatted again, %q prints %q (%v)", row.fileName, text, actual, again,
					againError)
			}
		}

		fromTree, treeError := formatter.FormatParsed(row.fileName, text, estree.ParseSourceFile(row.fileName, text))
		if fromTree != actual || (treeError == nil) != (nativeError == nil) {
			test.Errorf(
				"%s %q: from the guard's tree Formatter printed %q (%v), and parsing alone %q (%v)",
				row.fileName,
				text,
				fromTree,
				treeError,
				actual,
				nativeError,
			)
		}
	}
	// Both answers must occur, so a side that refuses everything, or nothing, can't read as agreement.
	if compared == 0 || refusedAsUpdates == 0 {
		test.Errorf("%d compared and %d refused as updates: one kind of answer is missing", compared, refusedAsUpdates)
	}
	test.Logf(
		"%d inputs: %d printed alike, %d refused by both, %d of them as an update of something that cannot be assigned",
		len(rows),
		compared,
		refusedByBoth,
		refusedAsUpdates,
	)
}
