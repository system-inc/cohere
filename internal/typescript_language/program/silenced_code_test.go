package program_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/moved_code"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// TestPartedByFormattingNamesTheCodeThatLeavesItsComment: each finding is on a name of its own, silenced by the comment
// of the line above it.
func TestPartedByFormattingNamesTheCodeThatLeavesItsComment(test *testing.T) {
	test.Parallel()
	layoutOf := func(text string) *moved_code.Layout {
		const fileName = tspath.RootedFilePath("/repository/Code.ts")
		return moved_code.LayoutOf(parser.ParseSourceFile(ast.SourceFileParseOptions{
			FileName: fileName, PathKey: tspath.PathKey(fileName),
		}, text, core.ScriptKindTS))
	}
	const before = "// one\nif(first) { second; }\n// two\nif(third) { fourth; }\n"
	for _, row := range []struct {
		name, formatted string
		want            []string
	}{
		{"nothing moves", before, nil},
		{"the code of one comment moves",
			"// one\nif(first) {\n    second;\n}\n// two\nif(third) { fourth; }\n", []string{"second"}},
		{"a comment is joined to another", "// one // two\nif(first) { second; }\nif(third) { fourth; }\n",
			[]string{"first", "second", "third", "fourth"}},
		{"a comment is gone", "// one\nif(first) { second; }\nif(third) { fourth; }\n", []string{"third", "fourth"}},
		{"code is gone", "// one\nif(first) { second; }\n// two\nif(third) {}\n",
			[]string{"first", "second", "third", "fourth"}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			var silenced []program.SilencedFinding
			for _, name := range []string{"first", "second", "third", "fourth"} {
				position := strings.Index(before, name)
				silenced = append(silenced, program.SilencedFinding{
					RuleName: name, Position: position, Comment: strings.LastIndex(before[:position], "//"),
				})
			}
			var got []string
			for _, finding := range program.PartedByFormatting(layoutOf(before), layoutOf(row.formatted), silenced) {
				got = append(got, finding.RuleName)
			}
			if !slices.Equal(got, row.want) {
				test.Errorf("parted are %v, want %v", got, row.want)
			}
		})
	}
}

// TestDescribePartedSaysEachCommentOnce names every rule a comment silences once, in order, and whether one statement
// or several hold them, whichever of the findings moved.
func TestDescribePartedSaysEachCommentOnce(test *testing.T) {
	test.Parallel()
	const text = "// one\nfirst; second;\n// two\nthird;\n"
	const fileName = tspath.RootedFilePath("/repository/Code.ts")
	layout := moved_code.LayoutOf(parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: fileName, PathKey: tspath.PathKey(fileName),
	}, text, core.ScriptKindTS))
	at := func(ruleName string, code string, comment string) program.SilencedFinding {
		return program.SilencedFinding{
			RuleName: ruleName, Position: strings.Index(text, code), Comment: strings.Index(text, comment),
		}
	}
	silenced := []program.SilencedFinding{
		at("rule-c", "third", "// two"), at("rule-b", "second", "// one"), at("rule-a", "first", "// one"),
		at("rule-a", "second", "// one"),
	}
	parted := []program.SilencedFinding{silenced[0], silenced[1], silenced[3]}
	said := program.DescribeParted(layout, parted, silenced)
	words := func(line string, names string, first string, last string) string {
		return "This file isn't formatted, because that would move the code this comment covers on line " + line +
			" to a line it doesn't cover. To keep the code as it is, write `/* cohere-disable " + names +
			" -- why */` on a line above " + first + " and its comments, and `/* cohere-enable " + names +
			" -- why */` on a line below " + last + ", in place of the comment."
	}
	want := []program.PartedComment{
		{Position: 0, Words: words("2", "rule-a, rule-b", "the first of the statements it covers code of", "the last")},
		{Position: strings.Index(text, "// two"), Words: words("4", "rule-c", "the whole statement it is in",
			"that statement")},
	}
	if !slices.Equal(said, want) {
		test.Errorf("said\n%+v\nwant\n%+v", said, want)
	}
}
