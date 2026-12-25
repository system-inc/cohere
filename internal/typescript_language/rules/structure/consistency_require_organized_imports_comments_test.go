package structure

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// organizedImportsCommentPlaces are what stands on an import's own lines, before it and after it, in every arrangement
// of up to two comments. Each `?` is a comment's words, which commentedSection makes different each time.
var organizedImportsCommentPlaces = struct{ before, after, preambles []string }{
	before: []string{"", "// ?\n", "/* ? */ /* ? */\n", "/* ? */ ", "// ? client-only features\n"},
	after:  []string{"", " // ?", " /* ? */ // ?", " /* ? */ /* ?\n */"},
	preambles: []string{
		"",
		"// Dependencies - Third-party\n",
		"// ?\n\n",
		"'use client';\n",
		"'use client'; // ?\n",
		"'use client'; // Uses client-only features\n// ?\n",
		"'use client' /* ? */;\n",
		"'use client';\n/* ? */\n/* ? */\n",
	},
}

// organizedImportsPairs are two imports that sort, that merge, and that are in order already.
var organizedImportsPairs = [][2]string{
	{"import zebra from 'zebra';", "import alpha from 'alpha';"},
	{"import { a } from 'alpha';", "import { b } from 'alpha';"},
	{"import { a /* ? */ } from 'alpha';", "import { b } from 'alpha';"},
	{"import alpha from 'alpha';", "import zebra from 'zebra';"},
}

// commentedSection numbers the comments of a section, so that each can be told from the others.
func commentedSection(parts ...string) string {
	pieces := strings.Split(strings.Join(parts, ""), "?")
	var written strings.Builder
	for index, piece := range pieces {
		if index > 0 {
			fmt.Fprintf(&written, "note %d", index)
		}
		written.WriteString(piece)
	}
	return written.String()
}

// writtenComments are a file's comments, sorted, without the ones the fix writes itself.
func writtenComments(sourceFile *ast.SourceFile) []string {
	written := []string{}
	for _, comment := range comments.All(sourceFile) {
		if !imports.IsHeaderComment(comment) && comment.Text != "// Uses client-only features" {
			written = append(written, comment.Text)
		}
	}
	slices.Sort(written)
	return written
}

// commentedSections are the pair under the preamble, with comments in every place around both imports.
func commentedSections(preamble string, pair [2]string) []string {
	places := organizedImportsCommentPlaces
	sources := []string{}
	for _, before := range places.before {
		for _, after := range places.after {
			for _, beforeSecond := range places.before {
				for _, afterSecond := range places.after {
					sources = append(sources, commentedSection(preamble, before, pair[0], after, "\n",
						beforeSecond, pair[1], afterSecond, "\n// ?\nexport const last = 1; // ?\n"))
				}
			}
		}
	}
	return sources
}

// Whatever comments stand around imports, every one of them is in the file once after the fix, and the file is then in
// order (#cqwd7jb). Where the fix has no place for one, the section is reported without a fix.
func TestConsistencyOrganizeImportsKeepsEveryComment(test *testing.T) {
	test.Parallel()
	for _, preamble := range organizedImportsCommentPlaces.preambles {
		for _, pair := range organizedImportsPairs {
			test.Run(preamble+pair[0]+pair[1], func(test *testing.T) {
				test.Parallel()
				reported := 0
				for _, source := range commentedSections(preamble, pair) {
					result := runOrganized(test, structureTree, source)
					reported += len(result.Diagnostics)
					if len(result.Diagnostics) > 0 && len(result.Diagnostics[0].Fixes) > 0 {
						expectEveryCommentKept(test, source, result)
					}
				}
				if reported == 0 {
					test.Error("no section is reported, so nothing here says anything")
				}
			})
		}
	}
}

// expectEveryCommentKept applies the one fix of a source and expects its comments in what the fix leaves, in order.
func expectEveryCommentKept(test *testing.T, source string, result rule_testing.Result) {
	test.Helper()
	fix := result.Diagnostics[0].Fixes[0]
	rewritten := source[:fix.Range.Pos()] + fix.Text + source[fix.Range.End():]
	again := runOrganized(test, structureTree, rewritten)
	want, got := writtenComments(result.SourceFile), writtenComments(again.SourceFile)
	if !slices.Equal(want, got) {
		test.Fatalf("the fix of\n%s\nholds the comments %q, want %q:\n%s", source, got, want, rewritten)
	}
	if len(again.Diagnostics) > 0 {
		test.Fatalf("the fix of\n%s\nis reported again:\n%s", source, rewritten)
	}
}

// A section in order stays silent with any comments its imports carry, so nobody is asked to delete one.
func TestConsistencyOrganizeImportsIsQuietAboutCommentsInOrder(test *testing.T) {
	test.Parallel()
	const header = "// Dependencies - Third-party\n"
	for _, source := range []string{
		header + "import alpha from 'alpha'; /* one */ // two\nimport zebra from 'zebra';\n",
		header + "import alpha from 'alpha';\nimport zebra from 'zebra'; /* one */ /* two */ // three\n",
		header + "// this one needs client-only features\nimport alpha from 'alpha';\n",
		header + "// Uses client-only features\nimport alpha from 'alpha';\n",
		"'use client'; // Uses client-only features\n\n" + header + "import alpha from 'alpha';\n" +
			"// Uses client-only features\nimport zebra from 'zebra';\n",
		"'use client'; // Uses client-only features\n\n" + header + "/* About alpha. */\nimport alpha from 'alpha';\n",
		"'use client'; // Uses client-only features\n\n" + header + "// Uses client-only features\n" +
			"import alpha from 'alpha';\n",
	} {
		rule_testing.ExpectClean(test, runOrganized(test, structureTree, source))
	}
}

// The rendering writes a directive's comment once, wherever the source had it, and takes no comment that belongs to
// code after the last import on its line.
func TestConsistencyOrganizeImportsTakesOnlyTheCommentsOfItsImports(test *testing.T) {
	test.Parallel()
	expectOrganizedFix(test, organizedImportsFixCase{
		tree:   structureTree,
		source: "'use client';\n// Uses client-only features\n" + importsOutOfOrder,
		fixed:  "'use client'; // Uses client-only features\n\n" + importsInOrder,
	})
	expectOrganizedFix(test, organizedImportsFixCase{
		tree:   structureTree,
		source: strings.TrimSuffix(importsOutOfOrder, "\n") + " console.info(alpha); // why\n",
		fixed:  importsInOrder + " console.info(alpha); // why\n",
	})
}

// organizedImportsUnplacedComments stand where the fix writes something of its own, so it has no place for them.
var organizedImportsUnplacedComments = []organizedImportsRangeSection{
	{"beside a directive", "'use client'; // why\n" + importsOutOfOrder},
	{"beside a directive, with the directive's own words in it",
		"'use client'; // Uses client-only features, since it reads the window\n" + importsOutOfOrder},
	{"before a directive's own comment",
		"'use client'; /* why */ // Uses client-only features\n/* About this file. */\n" + importsOutOfOrder},
	{"inside a directive", "'use client' /* why */;\n" + importsOutOfOrder},
}

func TestConsistencyOrganizeImportsHoldsBackWhereItWouldLoseAComment(test *testing.T) {
	test.Parallel()
	for _, section := range organizedImportsUnplacedComments {
		test.Run(section.name, func(test *testing.T) {
			test.Parallel()
			result := runOrganized(test, structureTree, section.source)
			rule_testing.ExpectFindings(test, result, "importsNotOrganized")
			rule_testing.ExpectNoRewrite(test, result.Diagnostics)
		})
	}
}

// A comment inside an import, between two tokens where no node starts or ends, moves with its import.
func TestConsistencyOrganizeImportsMovesACommentInsideAnImport(test *testing.T) {
	test.Parallel()
	source := "import * /* one */ as zebra from 'zebra'; // two\nimport alpha from 'alpha';\n"
	result := runOrganized(test, structureTree, source)
	rule_testing.ExpectFindings(test, result, "importsNotOrganized")
	if comments := writtenComments(result.SourceFile); len(comments) != 2 {
		test.Fatalf("the source holds the comments %q, want both", comments)
	}
	expectEveryCommentKept(test, source, result)
}
