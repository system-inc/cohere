package differential

import (
	"fmt"
	"strings"
)

// besideContext is how many lines Beside shows before and after the first difference, on each side.
const besideContext = 2

// Beside is a failure's account of an output held to a recorded one, so the red alone shows what moved (#fje72wc):
// FirstDifference's line, the lines around it on each side, numbered, and then each text whole with its length.
// expectedName and actualName say whose each text is, as "the fork's" and "ours".
func Beside(expectedName string, expected string, actualName string, actual string) string {
	expectedLines := strings.Split(expected, "\n")
	actualLines := strings.Split(actual, "\n")
	var account strings.Builder
	account.WriteString(FirstDifference(expected, actual))
	if line, differs := firstDifferingLine(expectedLines, actualLines); differs {
		writeAround(&account, expectedName, expectedLines, line)
		writeAround(&account, actualName, actualLines, line)
	}
	writeWhole(&account, expectedName, expected)
	writeWhole(&account, actualName, actual)
	return account.String()
}

// writeAround writes the lines of one side within besideContext of line, numbered from 1, the differing one
// marked, and says so where that side has ended before it.
func writeAround(account *strings.Builder, name string, lines []string, line int) {
	fmt.Fprintf(account, "\n%s, around line %d:", name, line+1)
	for index := max(0, line-besideContext); index <= line+besideContext && index < len(lines); index++ {
		marker := " "
		if index == line {
			marker = ">"
		}
		fmt.Fprintf(account, "\n  %s %4d | %s", marker, index+1, lines[index])
	}
	if line >= len(lines) {
		fmt.Fprintf(account, "\n  > %4d   (it has ended)", line+1)
	}
}

// writeWhole writes one side's text whole after its name and length, without the line ending it may end in, so
// the next heading starts the line after its last; the length says whether the text ended in one.
func writeWhole(account *strings.Builder, name string, text string) {
	fmt.Fprintf(account, "\n%s, whole, %d bytes:\n%s", name, len(text), strings.TrimSuffix(text, "\n"))
}
