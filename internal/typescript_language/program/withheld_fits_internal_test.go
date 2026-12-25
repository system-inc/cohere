package program

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/parser"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// parsedFixture is a text parsed as the file a name says it is.
func parsedFixture(fileName string, text string) *ast.SourceFile {
	return parser.ParseSourceFile(ast.SourceFileParseOptions{
		FileName: tspath.RootedFilePath(fileName),
		PathKey:  tspath.PathKey(fileName),
	}, text, core.EnsureScriptKindFromFileName(tspath.RootedFilePath(fileName)))
}

// An entry whose withheld findings do not fit the file's directives is a miss, never repaired (#kdee854). The bytes
// are the entry's, so a mismatch means the entry is wrong, and replaying it would mark a directive the walk would
// not, or none. Each kind of doubt is a miss, and the entry that fits replays, so the misses are about the doubt.
func TestAnEntryWhoseWithheldFindingsDoNotFitIsAMiss(test *testing.T) {
	test.Parallel()
	text := "// cohere-disable-next-line no-var\nvar a = 1;\n// cohere-disable-next-line\nvar b = 2;\n"
	entry := func(withheld ...LintCacheWithheld) LintCacheEntry {
		return LintCacheEntry{
			Path:        "/project/a.ts",
			ContentHash: HashContent(text),
			Rules:       []string{"no-var", "no-debugger"},
			Directives:  true,
			Withheld:    withheld,
		}
	}
	lookup := func(subject LintCacheEntry) bool {
		test.Helper()
		reuse, keys := adamicFixtureReuse(test, subject)
		_, hits := reuse.lookup(subject.Path, keys, parsedFixture(subject.Path, text), nil)
		return hits.pure
	}
	if !lookup(
		entry(LintCacheWithheld{RuleName: "no-var", Directive: 0}, LintCacheWithheld{RuleName: "no-var", Directive: 1}),
	) {
		test.Fatal("an entry whose withheld findings fit missed, so the misses below prove nothing")
	}
	for _, doubt := range []struct {
		name     string
		withheld LintCacheWithheld
	}{
		{"a directive index past the file's directives", LintCacheWithheld{RuleName: "no-var", Directive: 2}},
		{"a negative directive index", LintCacheWithheld{RuleName: "no-var", Directive: -1}},
		{"a place before the file", LintCacheWithheld{RuleName: "no-var", Directive: 0, Position: -1}},
		{"a place past the file's end", LintCacheWithheld{RuleName: "no-var", Directive: 0, Position: 1 << 20}},
		{"a directive that names another rule", LintCacheWithheld{RuleName: "no-debugger", Directive: 0}},
		{"a rule the entry did not run", LintCacheWithheld{RuleName: "no-empty", Directive: 1}},
	} {
		if lookup(entry(doubt.withheld)) {
			test.Errorf("an entry with %s replayed", doubt.name)
		}
	}
}

// The directives a replay checks an entry against are the ones the walk recorded it with, so in a JSX file they are
// those of its tree: here the second, which reading the text alone would miss.
func TestAnEntryOfAJsxFileFitsTheDirectivesOfItsTree(test *testing.T) {
	test.Parallel()
	text := "const a = <p>/* cohere-disable no-debugger */</p>;\n" +
		"const b = <p>Don't {/* cohere-disable-line no-var */}</p>;\n"
	entry := LintCacheEntry{
		Rules:    []string{"no-var"},
		Withheld: []LintCacheWithheld{{RuleName: "no-var", Directive: 0}},
	}
	if !withheldFits(entry, parsedFixture("/project/a.tsx", text), nil) {
		test.Error("the entry doesn't fit the file it was recorded from")
	}
}
