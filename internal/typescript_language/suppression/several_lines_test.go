package suppression

import (
	"slices"
	"strings"
	"testing"
)

// A `disable-next-line` comment written over several lines silences the line after the one it ends on (#zwnbytr).
//
// Every row's answer is ESLint 10.8.1's, run through its Linter API with `no-debugger` on, but where the row says
// otherwise: a directive after a star is none to ESLint, and here a star-continued comment is read past its stars.
func TestANextLineDirectiveCountsFromTheLineItEndsOn(test *testing.T) {
	test.Parallel()
	const next = "eslint-disable-next-line no-debugger"
	for _, row := range []struct {
		name, source string
		// reported is the lines, from 1, whose `debugger` is reported, and eslintReports ESLint's where it differs.
		reported, eslintReports []int
	}{
		{"on one line", "/* " + next + " */\ndebugger;\ndebugger;\n", []int{3}, nil},
		{"its reason runs on to a second line",
			"/* " + next + " --\n * the stop is wanted here */\ndebugger;\ndebugger;\n", []int{4}, nil},
		{"it starts on the second line", "/*\n   " + next + " */\ndebugger;\ndebugger;\n", []int{4}, nil},
		{"it starts on the second line, after a star", "/*\n * " + next + " */\ndebugger;\ndebugger;\n", []int{4},
			[]int{3, 4}},
		{"over three lines",
			"/* " + next + " --\n * the stop\n * is wanted here */\ndebugger;\ndebugger;\n", []int{5}, nil},
		{"with CRLF line endings",
			"/* " + next + " --\r\n * the stop is wanted here */\r\ndebugger;\r\ndebugger;\r\n", []int{4}, nil},
		{"code after it on its last line", "/* " + next + " --\n * why */ debugger;\ndebugger;\ndebugger;\n",
			[]int{2, 4},
			nil},
		{"code before it on its first line", "debugger; /* " + next + " --\n * why */\ndebugger;\ndebugger;\n",
			[]int{1, 4}, nil},
		{"a blank line under it", "/* " + next + " --\n * why */\n\ndebugger;\n", []int{4}, nil},
		{"in JSX braces", "const a = <p>\n{/* " + next + " --\n * why */}\n{(() => { debugger; })()}\n" +
			"{(() => { debugger; })()}\n</p>;\n", []int{5}, nil},
		{"it names no rule", "/* eslint-disable-next-line --\n * why */\ndebugger;\ndebugger;\n", []int{4}, nil},
	} {
		// A file parsed as JSX has its comments found from its tree and any other from its text, and both count alike.
		for _, fileName := range []string{"/repository/Source.ts", "/repository/View.tsx"} {
			test.Run(row.name+" in "+fileName, func(test *testing.T) {
				test.Parallel()
				index := Build(parseNamed(fileName, row.source))
				var reported []int
				for line, words := range strings.Split(row.source, "\n") {
					if !strings.Contains(words, "debugger;") {
						continue
					}
					if !suppressesAt(index, "no-debugger", offsetOfLine(row.source, line)) {
						reported = append(reported, line+1)
					}
				}
				if !slices.Equal(reported, row.reported) {
					test.Errorf("reported on lines %v, want %v", reported, row.reported)
				}
				if row.eslintReports != nil && slices.Equal(reported, row.eslintReports) {
					test.Errorf("reported on lines %v as ESLint does, where the row says the two differ", reported)
				}
				first := index.LineOf(strings.Index(row.source, "/*"))
				if line := index.Directives()[0].Line; line != first {
					test.Errorf("the directive is on line %d, want %d, where it starts", line, first)
				}
			})
		}
	}
}
