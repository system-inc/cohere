package main

import (
	"fmt"
	"slices"
	"strings"
)

// Now and then a program one of our tests started is killed by signal 9 from outside, under a second after it began
// (#qwq8h4h). Its test goes red, a good change is refused, and only the log shows that the change did nothing wrong. So
// a red test whose own output says a program was killed is said to have, where the red is read first.

// programKilledSaid is how Go says a program ended by signal 9, in the error its start or its wait returned.
const programKilledSaid = "signal: killed"

// programKilledMost is the most tests a red says this of. A Mac that kills one program may kill many, and a few say it.
const programKilledMost = 3

// saysProgramKilled is whether output, a failed test's own, says a program was killed. A test go stopped at its time
// limit prints other words, and a program it killed as it ended says nothing of where the kill came from.
func saysProgramKilled(output []string) bool {
	said := func(words string) bool {
		return slices.ContainsFunc(output, func(line string) bool { return strings.Contains(line, words) })
	}
	return said(programKilledSaid) && !said(timeoutPanic)
}

// programsKilled is what a red says of failed, its failed tests whose output says a program was killed, each by its
// package and name: a line for each of the first programKilledMost, its package named below module. It says what was
// seen and never that the change is innocent, since cohere's own code and some tests kill programs on purpose. A name
// Loom's reader wouldn't take is left out, since a landing's line is a public comment's.
func programsKilled(failed []string, module string) []string {
	lines := []string{}
	for _, key := range failed {
		importPath, test, _ := strings.Cut(key, " ")
		if len(lines) == programKilledMost {
			break
		}
		if !reportFailureNamesTest(test) {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s (%s): its output says a program was killed (`%s`). Where neither the "+
			"test nor cohere kills one, it came from outside, as in #qwq8h4h: look there first", test,
			belowModule(importPath, module), programKilledSaid))
	}
	return lines
}
