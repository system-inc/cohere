package doc_tags

import (
	"strings"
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

// firstWordAfter is the first word a tag's text carries after its name, or "" for a bare tag, so a row names each tag
// it finds by what it says.
func firstWordAfter(sourceFile *ast.SourceFile, tag *ast.Node) string {
	_, after, _ := strings.Cut(sourceFile.Text()[tag.Pos():tag.End()], "@"+tag.TagName().Text())
	words := strings.Fields(strings.ReplaceAll(after, "*/", ""))
	if len(words) == 0 {
		return ""
	}
	return words[0]
}

// TestInFileReadsEveryTagOfTheName reads a name's tags from every doc comment of a file, in source order: on a module
// `let`, a const, an interface, a class member, a parameter property, a method's parameter, a statement inside a
// function, an object literal's property and a stray comment at the file's end. Two in one comment are two, a tag
// whose text runs onto the next line is one, and a bare one is read too. A backticked mention mid-sentence, one inside
// a word, a string, a line comment, a plain block comment, a longer tag name, another name and a tag TypeScript
// defines are never read.
func TestInFileReadsEveryTagOfTheName(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
		tagName    string
		want       []string
	}{
		{
			"every place a doc comment sits",
			"/** @target let */\nlet hub = 1;\n" +
				"/** @target const */\nexport const table = new Map<string, number>();\n" +
				"/** @target interface */\ninterface HubInterface { count: number }\n" +
				"class Hub {\n" +
				"    /** @target member */\n    count = 0;\n" +
				"    constructor(/** @target property */ readonly name: string) {}\n" +
				"    touch(/** @target parameter */ into: number[]): void {\n" +
				"        /** @target statement */\n        into.push(hub);\n" +
				"    }\n" +
				"}\n" +
				"const settings = {\n    /** @target assignment */\n    hub: 1,\n};\n" +
				"/** @target end */\n",
			"target",
			[]string{"let", "const", "interface", "member", "property", "parameter", "statement", "assignment", "end"},
		},
		{
			"two in one comment, one running on, and a bare one",
			"/** @target first @target second */\nlet hub = 1;\n" +
				"/**\n * @target onto\n *   the next line\n */\nlet other = 2;\n" +
				"/** Says why. @target */\nlet third = 3;\n",
			"target",
			[]string{"first", "second", "onto", ""},
		},
		{
			"prose and strings",
			"/** Mentions the `@target` tag mid-sentence, in backticks, and shape@target inside a word.\n" +
				" * @targeted is longer. */\n" +
				"export const alias = '@target';\n" +
				"// @target a line comment\n/* @target a block comment */\nlet hub = 1;\n",
			"target",
			nil,
		},
		{"a file that never spells it", "/** @other why */\nlet hub = 1;\n", "target", nil},
		{"a tag TypeScript defines", "/** @deprecated why */\nlet hub = 1;\n", "deprecated", nil},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			sourceFile := parseForTags(test, testCase.sourceText)
			var got []string
			for _, tag := range InFile(sourceFile, testCase.tagName) {
				got = append(got, firstWordAfter(sourceFile, tag))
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
