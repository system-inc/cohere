package rule_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A name is one a file's code spells, alone or in a longer one. A comment that says it is none, so no edit to a plain
// comment changes the answer: a file whose name decodes to it through an escape answers no with a comment that writes
// it plainly and without one.
func TestFileNamesIdentifierHoldingReadsCodeAndNoComment(test *testing.T) {
	test.Parallel()
	const root = "/project"
	cases := map[string]struct {
		text string
		want bool
	}{
		"Declared.ts":       {"export type ExactType<T> = T;\n", true},
		"Referenced.ts":     {"export const shop = 1;\nexport type Held = ExactType<number>;\n", true},
		"Imported.ts":       {"import type { ExactType as Held } from './Declared';\nexport type { Held };\n", true},
		"StringName.ts":     {"export { shop as 'ExactType' } from './Referenced';\n", true},
		"Commented.ts":      {"// An ExactType is held here.\nexport const shop = 1;\n", false},
		"Documented.ts":     {"/** An ExactType is held here. */\nexport const shop = 1;\n", false},
		"LongerName.ts":     {"export type ExactTypeName = 'one';\n", true},
		"InASentence.ts":    {"export const shop = 'an ExactType is held here';\n", true},
		"Escaped.ts":        {"export type Exact\\u0054ype<T> = T;\n", false},
		"EscapedAndSaid.ts": {"// ExactType is meant here.\nexport type Exact\\u0054ype<T> = T;\n", false},
		"InAString.ts":      {"const shop = 1;\nexport { shop as 'Exact\\Type' };\n", false},
		"InAStringSaid.ts":  {"// ExactType\nconst shop = 1;\nexport { shop as 'Exact\\Type' };\n", false},
		"Split.ts":          {"export const shop = 'Exact\\\nType';\n", false},
		"SplitAndSaid.ts":   {"// ExactType\nexport const shop = 'Exact\\\nType';\n", false},
		"EscapedOther.ts":   {"export const tab = '\\t';\n", false},
		"Absent.ts":         {"export const shop = 1;\n", false},
	}
	files := map[string]string{
		root + "/tsconfig.json": `{ "compilerOptions": { "target": "ES2022", "lib": ["ES2022"], "module": "ESNext", ` +
			`"moduleResolution": "bundler", "types": [], "noEmit": true }, "include": ["*.ts"] }`,
	}
	for name, testCase := range cases {
		files[root+"/"+name] = testCase.text
	}
	graph, buildError := program.Build(program.Options{
		ConfigurationFileName: root + "/tsconfig.json",
		CurrentDirectory:      root,
		FileSystem:            program.NewMemoryFileSystem(files),
	})
	if buildError != nil {
		test.Fatal(buildError)
	}
	for name, testCase := range cases {
		sourceFile := graph.Program.GetSourceFile(tspath.RootedFilePath(root + "/" + name))
		if sourceFile == nil {
			test.Fatalf("the program holds no %s", name)
		}
		if got := rule.FileNamesIdentifierHolding(sourceFile, "ExactType"); got != testCase.want {
			test.Errorf("%s names ExactType: %v, want %v", name, got, testCase.want)
		}
	}
}
