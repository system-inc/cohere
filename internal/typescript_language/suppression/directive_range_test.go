package suppression

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/core"
)

const (
	disableDebugger = "/* eslint-disable no-debugger */"
	enableDebugger  = "/* eslint-enable no-debugger */"
)

var (
	rangeTestComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	rangeTestCode    = regexp.MustCompile(`\b(debugger|var)\b`)
)

// stillReported is each `debugger` and `var` of source, outside its comments, that index doesn't silence for
// no-debugger and no-var, as `line:column rule`, both counted from one.
func stillReported(index *Index, source string) []string {
	code := rangeTestComment.ReplaceAllStringFunc(source, func(comment string) string {
		return strings.Repeat(" ", len(comment))
	})
	reported := []string{}
	for _, word := range rangeTestCode.FindAllStringIndex(code, -1) {
		ruleName := "no-debugger"
		if code[word[0]:word[1]] == "var" {
			ruleName = "no-var"
		}
		if !index.Suppresses(ruleName, core.NewTextRange(word[0], word[1])) {
			line := strings.Count(source[:word[0]], "\n") + 1
			column := word[0] - strings.LastIndexByte(source[:word[0]], '\n')
			reported = append(reported, fmt.Sprintf("%d:%d %s", line, column, ruleName))
		}
	}
	return reported
}

// A range runs from its comment to the enable, not from line to line, and ends for each rule by itself (#ynzrxq4).
//
// Every row's answer is that of ESLint 10.8.1's own apply-disable-directives.js, given each comment and each statement
// where it starts.
func TestARangeRunsFromItsCommentToItsEnable(test *testing.T) {
	test.Parallel()
	const opens = disableDebugger
	const ends = enableDebugger
	const bothRules = "/* eslint-disable no-debugger, no-var */"
	for _, row := range []struct {
		name, source string
		reported     []string
	}{
		{"both on one line", opens + " debugger; " + ends + "\ndebugger;\n", []string{"2:1 no-debugger"}},
		{"both on one line, with CRLF",
			opens + " debugger; " + ends + "\r\ndebugger;\r\n", []string{"2:1 no-debugger"}},
		{"code after the enable", opens + " debugger; " + ends + " debugger;\ndebugger;\n",
			[]string{"1:76 no-debugger", "2:1 no-debugger"}},
		{"code before the disable", "debugger; " + opens + " debugger;\ndebugger;\n", []string{"1:1 no-debugger"}},
		{"code before, between and after", "debugger; " + opens + " debugger; " + ends + " debugger;\ndebugger;\n",
			[]string{"1:1 no-debugger", "1:86 no-debugger", "2:1 no-debugger"}},
		{"code after an enable on a later line", opens + "\ndebugger;\ndebugger; " + ends + " debugger;\ndebugger;\n",
			[]string{"3:43 no-debugger", "4:1 no-debugger"}},
		{"code against both comments", "debugger;" + opens + "debugger;" + ends + "debugger;\n",
			[]string{"1:1 no-debugger", "1:82 no-debugger"}},
		{"nothing between them", opens + ends + "\ndebugger;\n", []string{"2:1 no-debugger"}},
		{"closed and opened again on one line",
			opens + " debugger; " + ends + " debugger; " + opens + " debugger;\ndebugger;\n",
			[]string{"1:76 no-debugger"}},
		{"opened and closed twice on one line",
			opens + " debugger; " + ends + " debugger; " + opens + " debugger; " + ends + " debugger;\n",
			[]string{"1:76 no-debugger", "1:161 no-debugger"}},
		{"an enable before the disable on its line", ends + " " + opens + " debugger;\ndebugger;\n", []string{}},
		{"two disables on one line, then one enable", opens + " " + opens + " debugger; " + ends + "\ndebugger;\n",
			[]string{"2:1 no-debugger"}},
		{"two disables on lines of their own, then one enable",
			opens + "\n" + opens + "\ndebugger;\n" + ends + "\ndebugger;\n",
			[]string{"5:1 no-debugger"}},
		{"a bare disable and a bare enable",
			"/* eslint-disable */ debugger; /* eslint-enable */\ndebugger;\n", []string{"2:1 no-debugger"}},
		{"a named disable and a bare enable", opens + " debugger; /* eslint-enable */\ndebugger;\n",
			[]string{"2:1 no-debugger"}},
		{"a bare disable and a named enable",
			"/* eslint-disable */ var a; debugger; " + ends + "\nvar b; debugger;\n", []string{"2:8 no-debugger"}},
		{"a bare disable, enabled a rule at a time",
			"/* eslint-disable */\nvar a; debugger;\n" + ends +
				"\nvar b; debugger;\n/* eslint-enable no-var */\nvar c;\n",
			[]string{"4:8 no-debugger", "6:1 no-var"}},
		{"two rules disabled and one enabled, on one line",
			bothRules + " var a; debugger; " + ends + "\nvar b; debugger;\n",
			[]string{"2:8 no-debugger"}},
		{"two rules disabled and one enabled, on later lines",
			bothRules + "\nvar a; debugger;\n" + ends + "\nvar b; debugger;\n", []string{"4:8 no-debugger"}},
		{"two rules disabled apart and enabled at once",
			opens + "\n/* eslint-disable no-var */\nvar a; debugger;\n/* eslint-enable no-var, no-debugger */\n" +
				"var b; debugger;\n",
			[]string{"5:1 no-var", "5:8 no-debugger"}},
		{"a named range inside a bare one",
			"/* eslint-disable */\n" + opens + " debugger; " + ends + " debugger; var a;\n",
			[]string{"2:76 no-debugger"}},
		{"an enable for another rule", opens + " debugger; /* eslint-enable no-var */\ndebugger;\n", []string{}},
		{"an enable over two lines", opens + "\ndebugger; /* eslint-enable no-debugger --\n * why */ debugger;\n",
			[]string{"3:11 no-debugger"}},
		{"a disable over two lines",
			"debugger; /* eslint-disable no-debugger --\n * why */ debugger; " + ends + " debugger;\n",
			[]string{"1:1 no-debugger", "2:53 no-debugger"}},
		{"a statement that starts before the disable",
			"var a = 1, /* eslint-disable no-var */ b = 2;\nvar c;\n", []string{"1:1 no-var"}},
		{"a statement that ends after the enable",
			"/* eslint-disable no-var */ var a = 1, /* eslint-enable no-var */ b = 2;\nvar c;\n",
			[]string{"2:1 no-var"}},
		{"a disable-line beside an enable", "debugger; /* eslint-disable-line no-debugger */ " + ends + "\ndebugger;\n",
			[]string{"2:1 no-debugger"}},
	} {
		// A file parsed as JSX has its comments found from its tree and any other from its text, and both count alike.
		for _, fileName := range []string{"/repository/Source.ts", "/repository/View.tsx"} {
			test.Run(row.name+" in "+fileName, func(test *testing.T) {
				test.Parallel()
				if reported := stillReported(Build(parseNamed(fileName, row.source)), row.source); !slices.Equal(
					reported, row.reported) {
					test.Errorf("reported %v, want %v, in %q", reported, row.reported, row.source)
				}
			})
		}
	}
}

// In JSX the comments stand in braces, and the code between and around them is judged as anywhere else.
func TestARangeInJsxBracesRunsFromItsComment(test *testing.T) {
	test.Parallel()
	const stop = "{(() => { debugger; })()}"
	for _, row := range []struct {
		name, source string
		reported     []string
	}{
		{"both on one line", "const a = <p>{" + disableDebugger + "}" + stop + "{" + enableDebugger + "}</p>;\n" +
			"const b = <p>" + stop + "</p>;\n", []string{"2:24 no-debugger"}},
		{"code around them", "const a = <p>" + stop + "{" + disableDebugger + "}" + stop + "{" + enableDebugger + "}" +
			stop + "</p>;\n", []string{"1:24 no-debugger", "1:141 no-debugger"}},
		{"on lines of their own", "const a = <p>\n" + stop + "\n{" + disableDebugger + "}\n" + stop + "\n{" +
			enableDebugger + "}\n" + stop + "\n</p>;\n", []string{"2:11 no-debugger", "6:11 no-debugger"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			index := Build(parseNamed("/repository/View.tsx", row.source))
			if reported := stillReported(index, row.source); !slices.Equal(reported, row.reported) {
				test.Errorf("reported %v, want %v, in %q", reported, row.reported, row.source)
			}
		})
	}
}

// A range written the usual way, each comment on a line of its own with the same names, silences every byte from the
// first comment's line to the second's, those lines whole, and nothing else. ESLint reports what starts before the
// comment on an indented line, and what is about the `enable` itself.
func TestARangeWithItsCommentsOnLinesOfTheirOwnCoversWholeLines(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, source string
		first, last  int
	}{
		{"the whole file but its end",
			"/* eslint-disable a */\none();\ntwo();\n/* eslint-enable a */\nthree();\n", 0, 3},
		{"in the middle", "one();\n/* eslint-disable a */\ntwo();\n/* eslint-enable a */\nthree();\n", 1, 3},
		{"never enabled", "one();\n/* eslint-disable a */\ntwo();\nthree();\n", 1, 4},
		{"indented",
			"f(() => {\n    /* eslint-disable a */\n    two();\n    /* eslint-enable a */\n    three();\n});\n",
			1, 3},
		{"indented by tabs", "{\n\t/* eslint-disable a */\n\ttwo();\n\t/* eslint-enable a */\n\tthree();\n}\n", 1, 3},
		{"with reasons", "/* eslint-disable a -- why */\ntwo();\n/* eslint-enable a -- done */\nthree();\n", 0, 2},
		{"blanks after the comments", "/* eslint-disable a */  \ntwo();\n/* eslint-enable a */ \t\nthree();\n", 0, 2},
		{"with CRLF", "one();\r\n/* eslint-disable a */\r\ntwo();\r\n/* eslint-enable a */\r\nthree();\r\n", 1, 3},
		{"two rules in both", "/* eslint-disable a, b */\ntwo();\n/* eslint-enable a, b */\nthree();\n", 0, 2},
		{"no names in either", "/* eslint-disable */\ntwo();\n/* eslint-enable */\nthree();\n", 0, 2},
		{"cohere's spelling", "/* cohere-disable a */\ntwo();\n/* cohere-enable a */\nthree();\n", 0, 2},
		{"a disable over several lines",
			"one();\n/*\n * eslint-disable a -- why\n */\ntwo();\n/* eslint-enable a */\n", 1, 5},
		{"the enable ends the file", "/* eslint-disable a */\ntwo();\n/* eslint-enable a */", 0, 2},
		{"in JSX braces",
			"const a = <p>\n    {/* eslint-disable a */}\n    <b />\n    {/* eslint-enable a */}\n    <i />\n" +
				"</p>;\n", 1, 3},
		{"in JSX braces with blanks",
			"const a = <p>\n  { /* eslint-disable a */ }\n  <b />\n  { /* eslint-enable a */ }\n" +
				"</p>;\n", 1, 3},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			index := Build(parseNamed("/repository/View.tsx", row.source))
			for offset := range len(row.source) + 1 {
				line := index.LineOf(offset)
				want := line >= row.first && line <= row.last
				if got := suppressesAt(index, "a", offset); got != want {
					test.Errorf("a finding at offset %d, on line %d, silenced %v, want %v", offset, line+1, got, want)
				}
			}
		})
	}
}

// An enable names a rule by any spelling a disable may name it by, whichever of them opened the range.
func TestAnEnableEndsTheRangeUnderAnotherSpelling(test *testing.T) {
	test.Parallel()
	const twin = "nexus/no-use-before-define"
	const core = "no-use-before-define"
	for _, row := range []struct {
		disabled, enabled string
		spelling          Spelling
		isEnded           bool
	}{
		{twin, twin, twinSpelling, true},
		{twin, core, twinSpelling, true},
		{core, twin, twinSpelling, true},
		{core, core, twinSpelling, true},
		{core, "structure/no-use-before-define", twinSpelling, false},
		{core, twin, nil, false},
	} {
		source := "/* eslint-disable " + row.disabled + " */\none();\n/* eslint-enable " + row.enabled + " */\ntwo();\n"
		index := buildText(source)
		index.SetSpelling(row.spelling)
		if !suppressesAt(index, core, strings.Index(source, "one();")) {
			test.Errorf("%s doesn't open a range", row.disabled)
		}
		if isEnded := !suppressesAt(index, core, strings.Index(source, "two();")); isEnded != row.isEnded {
			test.Errorf("%s ends the range of %s %v, want %v", row.enabled, row.disabled, isEnded, row.isEnded)
		}
	}
}

// A finding about the file itself, an empty range at its first byte, is silenced by a range opened anywhere on the
// first line that goes on past it, whatever stands before it there. A finding about the code at that byte isn't.
func TestAFindingAboutTheFileIsJudgedByTheFirstLine(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, source                     string
		silencesTheFile, silencesTheCode bool
	}{
		{"alone on the first line", "/* eslint-disable a */\none();\n", true, true},
		{"after a directive", "'use client'; /* eslint-disable a */\none();\n", true, false},
		{"after a directive, ended on its line",
			"'use client'; /* eslint-disable a */ /* eslint-enable a */\none();\n", false, false},
		{"after a directive, ended behind code on its line",
			"'use client'; /* eslint-disable a */ one(); /* eslint-enable a */\n", false, false},
		{"after a directive, ended for another rule",
			"'use client'; /* eslint-disable a */ /* eslint-enable b */\none();\n", true, false},
		{"after a directive, ended on the next line",
			"'use client'; /* eslint-disable a */\n/* eslint-enable a */\none();\n", true, false},
		{"at the first byte, ended on its line", "/* eslint-disable a */ one(); /* eslint-enable a */\n", true, true},
		{"for the line alone", "'use client'; // eslint-disable-line a\none();\n", true, true},
		{"after a directive, for another rule", "'use client'; /* eslint-disable b */\none();\n", false, false},
		{"on the second line", "'use client';\n/* eslint-disable a */\none();\n", false, false},
		{"under a hashbang", "#!/usr/bin/env node\n/* eslint-disable a */\none();\n", false, false},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			index := buildText(row.source)
			if got := index.Suppresses("a", core.NewTextRange(0, 0)); got != row.silencesTheFile {
				test.Errorf("a finding about the file silenced %v, want %v", got, row.silencesTheFile)
			}
			if got := suppressesAt(index, "a", 0); got != row.silencesTheCode {
				test.Errorf("a finding about the first code silenced %v, want %v", got, row.silencesTheCode)
			}
		})
	}
}

// A caller that knows only a line is told whether a range covers any part of it.
func TestCoversAnswersForAnyPartOfALine(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name, source string
		covered      []int
	}{
		{"both comments on one line",
			"one();\n/* eslint-disable a */ two(); /* eslint-enable a */\nthree();\n", []int{1}},
		{"code before the disable", "one(); /* eslint-disable a */\ntwo();\n/* eslint-enable a */\nthree();\n",
			[]int{0, 1, 2}},
		{"code after the enable", "/* eslint-disable a */\none();\n/* eslint-enable a */ two();\nthree();\n",
			[]int{0, 1, 2}},
		{"an enable for another rule", "/* eslint-disable a */ one(); /* eslint-enable b */\ntwo();\n", []int{0, 1, 2}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			directive := buildText(row.source).Directives()[0]
			covered := []int{}
			for line := range strings.Count(row.source, "\n") + 1 {
				if directive.Covers("a", line) {
					covered = append(covered, line)
				}
			}
			if !slices.Equal(covered, row.covered) {
				test.Errorf("covers lines %v, want %v, counted from zero", covered, row.covered)
			}
		})
	}
}
