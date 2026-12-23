// Package differential names where a formatter's output first departs from the output it was held to.
//
// It once measured candidate formatters against the Prettier fork over whole corpora; the fork has left cohere
// (#mjecaaw), and what its comparisons shared, naming the first difference, is what the golden-backed tests
// still use.
package differential

import (
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/text"
)

// FirstDifference names the first line where two outputs diverge.
//
// A line, not a byte offset, because the reader is going to open the file. Both lines are quoted so a
// whitespace-only difference is visible rather than looking like two identical strings.
func FirstDifference(expected string, actual string) string {
	expectedLines := strings.Split(expected, "\n")
	actualLines := strings.Split(actual, "\n")
	line, differs := firstDifferingLine(expectedLines, actualLines)
	if !differs {
		return "identical by line, different by bytes (a trailing newline or a carriage return)"
	}
	return fmt.Sprintf("line %d: want %q, got %q", line+1, truncate(lineAt(expectedLines, line)),
		truncate(lineAt(actualLines, line)))
}

// firstDifferingLine is the index of the first line the two sides do not share, a line only one side has
// included, and whether there is one.
func firstDifferingLine(expectedLines []string, actualLines []string) (int, bool) {
	for line := 0; line < len(expectedLines) || line < len(actualLines); line++ {
		if line >= len(expectedLines) || line >= len(actualLines) || expectedLines[line] != actualLines[line] {
			return line, true
		}
	}
	return 0, false
}

// lineAt is lines' line at index, or nothing past its end, where the other side's line is compared to none.
func lineAt(lines []string, index int) string {
	if index < len(lines) {
		return lines[index]
	}
	return ""
}

func truncate(line string) string {
	const limit = 120
	if len(line) <= limit {
		return line
	}
	return text.Shorten(line, limit) + "…"
}
