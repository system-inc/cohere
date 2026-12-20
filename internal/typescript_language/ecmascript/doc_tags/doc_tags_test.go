package doc_tags

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// parseForTags parses source text the way the rule harness does, so the tags are read from the tree the rules walk.
func parseForTags(test *testing.T, sourceText string) *ast.SourceFile {
	test.Helper()
	fileName := tspath.NormalizePath("/repository/source/Thing.ts")
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName),
		PathKey:  tspath.PathKey(fileName),
	}, sourceText, core.ScriptKindTS)
	if sourceFile == nil {
		test.Fatal("could not parse")
	}
	return sourceFile
}

// TestNamedReadsEachTagsReason reads the first statement's tags of one name and the reason each carries: on one
// line, running onto the next, bare at the comment's end, and bare before another tag. A tag of another name, a
// tag TypeScript defines, and a line comment's text are never read.
func TestNamedReadsEachTagsReason(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		tagName    string
		want       []string
	}{
		{
			"a reason on one line",
			"/** @target projects merge into it */\ninterface Thing {}\n",
			"target",
			[]string{"projects merge into it"},
		},
		{
			"a reason onto the next line",
			"/**\n * @target projects merge\n *   into it\n */\ninterface Thing {}\n",
			"target",
			[]string{"projects merge into it"},
		},
		{"a bare tag", "/** Says why. @target */\ninterface Thing {}\n", "target", []string{""}},
		{
			"a bare tag before another",
			"/**\n * @target\n * @other why\n */\ninterface Thing {}\n",
			"target",
			[]string{""},
		},
		{
			"two of the name",
			"/** @target first @target second */\ninterface Thing {}\n",
			"target",
			[]string{"first", "second"},
		},
		{"another name", "/** @other why */\ninterface Thing {}\n", "target", nil},
		{"a tag TypeScript defines", "/** @deprecated why */\ninterface Thing {}\n", "deprecated", nil},
		{"a line comment", "// @target why\ninterface Thing {}\n", "target", nil},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			sourceFile := parseForTags(test, testCase.sourceText)
			var got []string
			for _, tag := range Named(sourceFile, sourceFile.Statements.Nodes[0], testCase.tagName) {
				got = append(got, Reason(sourceFile, tag))
			}
			if len(got) != len(testCase.want) {
				test.Fatalf("read %q, want %q", got, testCase.want)
			}
			for index := range got {
				if got[index] != testCase.want[index] {
					test.Fatalf("read %q, want %q", got, testCase.want)
				}
			}
		})
	}
}

// TestInFileReadsEveryTagOfTheName reads a name's tags from every doc comment of a file, in source order: on a module
// `let`, a const, an interface, a class member, a parameter property, a method's parameter, a statement inside a
// function, an object literal's property and a stray comment at the file's end. A backticked mention mid-sentence, one
// inside a word, a string, a line comment, a plain block comment and a longer tag name are never read.
func TestInFileReadsEveryTagOfTheName(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		want       []string
	}{
		{
			"every place a doc comment sits",
			"/** @target a module let */\nlet hub = 1;\n" +
				"/** @target a const */\nexport const table = new Map<string, number>();\n" +
				"/** @target an interface */\ninterface HubInterface { count: number }\n" +
				"class Hub {\n" +
				"    /** @target a member */\n    count = 0;\n" +
				"    constructor(/** @target a parameter property */ readonly name: string) {}\n" +
				"    touch(/** @target a parameter */ into: number[]): void {\n" +
				"        /** @target a statement */\n        into.push(hub);\n" +
				"    }\n" +
				"}\n" +
				"const settings = {\n    /** @target a property */\n    hub: 1,\n};\n" +
				"/** @target the file's end */\n",
			[]string{
				"a module let", "a const", "an interface", "a member", "a parameter property", "a parameter",
				"a statement", "a property", "the file's end",
			},
		},
		{
			"prose and strings",
			"/** Mentions the `@target` tag mid-sentence, in backticks, and shape@target inside a word.\n" +
				" * @targeted is longer. */\n" +
				"export const alias = '@target';\n" +
				"// @target a line comment\n/* @target a block comment */\nlet hub = 1;\n",
			nil,
		},
		{"a file that never spells it", "/** @other why */\nlet hub = 1;\n", nil},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			sourceFile := parseForTags(test, testCase.sourceText)
			var got []string
			for _, tag := range InFile(sourceFile, "target") {
				got = append(got, Reason(sourceFile, tag))
			}
			if len(got) != len(testCase.want) {
				test.Fatalf("read %q, want %q", got, testCase.want)
			}
			for index := range got {
				if got[index] != testCase.want[index] {
					test.Fatalf("read %q, want %q", got, testCase.want)
				}
			}
		})
	}
}
