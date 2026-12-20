package native

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/format/markdown/markdown_testing"
	"github.com/system-inc/cohere/internal/format/oracle_testing"
	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// byteOrderMarkRowsKeepingMarkers are the rows, by file name and variant, whose emphasis markers the fork rewrites
// and ours keeps as written (#ztfxyw0): each differs from the fork's answer by markers alone, and keeps the
// input's (see markdown_testing.Compare).
var byteOrderMarkRowsKeepingMarkers = map[string]bool{
	"probe.md, cr":                true,
	"probe.md, both, crlf + mark": true,
}

// TestByteOrderMarksAndCarriageReturnsMatchTheFork: main/core.js strips a byte order
// mark and turns carriage returns into newlines before any printer runs, and Formatter does the same
// once for all of them, so no printer has to. Measured with the normalization removed: markdown and
// TypeScript print a carriage-return file differently from the fork, while the others happen to
// tolerate it, which is luck a new printer should not have to rely on.
//
// Ten file names under four variants were 40 rows, and they were cut (#zs1tjbq) to the 9 below, the rows that
// catch mutants planted in native's normalization and routing and in the printers behind it: 40 of them, each a
// flipped condition, an off-by-one, a dropped case or a wrong name or option behind a switch, every one run
// against every row. The set keeps, for each mutant it caught, two rows that catch it where the whole set had
// two, and its first row, its plainest case, and after the cut every mutant fails exactly the tests it failed
// before. The normalization is one path for every language, Formatter's, so the five languages whose rows catch
// its mutants (TypeScript, TSX, package.json, markdown and yaml) prove it for the rest.
//
// The markdown rows keep their emphasis as written where the fork rewrites it (#ztfxyw0), listed in
// byteOrderMarkRowsKeepingMarkers.
func TestByteOrderMarksAndCarriageReturnsMatchTheFork(test *testing.T) {
	test.Parallel()
	sources := map[string]string{
		"probe.ts":     "const a = { b: 1 }\n// comment\nconst c = `line\nline`\n",
		"probe.tsx":    "const view = <div className='x'>{a}</div>\n",
		"package.json": "{\"name\":\"probe\",\"files\":[]}\n",
		"probe.md":     "# Title\n\nSome *text*\nacross lines.\n\n- a\n- b\n",
		"probe.yml":    "- a\n-   b: 'c'\n",
	}
	variants := map[string]func(string) string{
		"byte order mark":   func(text string) string { return "\ufeff" + text },
		"crlf":              func(text string) string { return strings.ReplaceAll(text, "\n", "\r\n") },
		"cr":                func(text string) string { return strings.ReplaceAll(text, "\n", "\r") },
		"both, crlf + mark": func(text string) string { return "\ufeff" + strings.ReplaceAll(text, "\n", "\r\n") },
	}
	rows := []struct{ fileName, variantName string }{
		{"probe.ts", "byte order mark"},
		{"probe.tsx", "crlf"},
		{"probe.tsx", "cr"},
		{"package.json", "crlf"},
		{"package.json", "cr"},
		{"probe.md", "cr"},
		{"probe.md", "both, crlf + mark"},
		{"probe.yml", "cr"},
		{"probe.yml", "both, crlf + mark"},
	}

	options := format_testing.StandardForPrinterTests()
	// The oracle's answers, recorded (see oracle_testing), so no JavaScript runs here.
	oracle := oracle_testing.Open(test, test.Name()).Formatter(options)
	formatter := Formatter{Options: options}
	compared := 0
	for _, row := range rows {
		if !formatter.Handles(row.fileName) {
			test.Fatalf("%s has no native printer, so this test would pass over it", row.fileName)
		}
		input := variants[row.variantName](sources[row.fileName])
		expected := oracle.Format(row.fileName, input)
		if expected.Refused() {
			test.Fatalf("the oracle failed on %s, %s: %v", row.fileName, row.variantName, expected)
		}
		actual, formatError := formatter.Format(row.fileName, input)
		if formatError != nil {
			test.Errorf("%s, %s: %v", row.fileName, row.variantName, formatError)
			continue
		}
		departures := markdown_testing.Departures{
			KeepsMarkers: byteOrderMarkRowsKeepingMarkers[row.fileName+", "+row.variantName],
		}
		if compareError := markdown_testing.Compare(expected, input, actual, departures); compareError != nil {
			test.Errorf("%s, %s: %v", row.fileName, row.variantName, compareError)
		}
		compared++
	}
	if compared != len(rows) {
		test.Fatalf("compared %d of %d", compared, len(rows))
	}
}
