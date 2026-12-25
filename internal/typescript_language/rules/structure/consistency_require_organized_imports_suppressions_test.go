package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// organizedImportsComment is a comment beside imports, with its line ending.
type organizedImportsComment struct{ name, comment string }

// organizedImportsSuppressions is every shape a comment that silences one line is written in, and every spelling of a
// lint disable.
func organizedImportsSuppressions() []organizedImportsComment {
	suppressions := []organizedImportsComment{
		{"in a block", "/* eslint-disable-next-line some-rule -- why */\n"},
		{"its reason over two lines", "/* eslint-disable-next-line some-rule --\n * why */\n"},
		{"on a block's second line, after a star", "/*\n * eslint-disable-next-line some-rule -- why\n */\n"},
		{"on a block's second line", "/*\n   eslint-disable-next-line some-rule -- why */\n"},
		{"on a block's second line, with CRLF line endings",
			"/*\r\n * eslint-disable-next-line some-rule -- why\r\n */\r\n"},
		{"after a tab", "//\teslint-disable-next-line some-rule -- why\n"},
		{"after a no-break space", "//\u00a0eslint-disable-next-line some-rule -- why\n"},
		{"a TypeScript directive", "// @ts-ignore\n"},
		{"a TypeScript directive after three slashes", "/// @ts-expect-error\n"},
		{"a TypeScript directive in a block", "/* @ts-ignore */\n"},
		{"a TypeScript directive on a block's second line", "/*\n * @ts-expect-error */\n"},
		{"a TypeScript directive under words", "/* why\n   @ts-ignore */\n"},
	}
	for _, spelling := range []string{
		directives.DirectiveCohere, directives.DirectiveVerify, directives.DirectiveEslint, directives.DirectiveOxlint,
	} {
		suppressions = append(suppressions, organizedImportsComment{"in a line comment, " + spelling,
			"// " + spelling + "-next-line some-rule -- why\n"})
	}
	return suppressions
}

// organizedImportsPlainComments silence nothing, though each reads much like one that does.
var organizedImportsPlainComments = []organizedImportsComment{
	{"no comment", ""},
	{"plain words", "// why\n"},
	{"a longer word", "// eslint-disabled-next-line some-rule\n"},
	{"a directive after words", "/* why\n * eslint-disable-next-line some-rule */\n"},
	{"a TypeScript directive above a block's last line", "/* @ts-ignore\n */\n"},
}

// A comment that silences a check stays over the import it was written for, in every shape and spelling its reader
// honors, so the section is reported with no fix where the fix would put another statement under it (#mzgpvt8). A
// comment that silences nothing holds back no fix.
func TestConsistencyOrganizeImportsLeavesASuppressionOverItsOwnImport(test *testing.T) {
	test.Parallel()
	for _, place := range []struct{ name, before, after string }{
		{"on an import that would merge", "// Dependencies - Third-party\nimport { a } from 'alpha';\n",
			"import { b } from 'alpha';\n"},
		{"over a blank line above the section", "", "\nimport zebra from 'zebra';\nimport alpha from 'alpha';\n"},
	} {
		expectFix := func(written organizedImportsComment, wantsFix bool) {
			test.Run(place.name+", "+written.name, func(test *testing.T) {
				test.Parallel()
				result := runOrganized(test, structureTree, place.before+written.comment+place.after)
				rule_testing.ExpectFindings(test, result, "importsNotOrganized")
				if !wantsFix {
					rule_testing.ExpectNoRewrite(test, result.Diagnostics)
					return
				}
				if len(result.Diagnostics) != 1 || len(result.Diagnostics[0].Fixes) == 0 {
					test.Error("offers no fix, want one, since the comment silences nothing")
				}
			})
		}
		for _, suppression := range organizedImportsSuppressions() {
			expectFix(suppression, false)
		}
		for _, plain := range organizedImportsPlainComments {
			expectFix(plain, true)
		}
	}
}

// A TypeScript directive counts for the comment it is in, so one before and one after a plain comment leave the merge
// under that comment its fix.
func TestConsistencyOrganizeImportsReadsATypeScriptDirectiveInItsOwnComment(test *testing.T) {
	test.Parallel()
	const header = "// Dependencies - Third-party\n"
	const zebra = "// @ts-ignore\nimport zebra from 'zebra';\n"
	const below = "\n// @ts-ignore\nexport const all = a + b;\n"
	result := runOrganized(test, structureTree, header+zebra+
		"import { a } from 'alpha';\n// why\nimport { b } from 'alpha';\n"+below)
	rule_testing.ExpectFindings(test, result, "importsNotOrganized")
	rule_testing.ExpectFixedSource(test, result, header+"// why\nimport { a, b } from 'alpha';\n"+zebra+below)
}

// Right above the first import, a disable for the next line goes with that import, and any other suppression, which
// the fix would leave over whichever import sorts first, holds the fix back.
func TestConsistencyOrganizeImportsMovesANextLineDisableWithTheFirstImport(test *testing.T) {
	test.Parallel()
	const zebra = "import zebra from 'zebra';\n"
	const react = "import React from 'react';\n"
	for _, suppression := range organizedImportsSuppressions() {
		test.Run(suppression.name, func(test *testing.T) {
			test.Parallel()
			result := runOrganized(test, structureTree, suppression.comment+zebra+react)
			rule_testing.ExpectFindings(test, result, "importsNotOrganized")
			if !strings.Contains(suppression.comment, "-next-line") {
				rule_testing.ExpectNoRewrite(test, result.Diagnostics)
				return
			}
			// The line ending after the comment is the rendering's own.
			rule_testing.ExpectFixedSource(test, result, "// Dependencies - Platform\n"+react+
				"\n// Dependencies - Third-party\n"+strings.TrimRight(suppression.comment, "\r\n")+"\n"+zebra)
		})
	}
}

// importsOutOfOrder are two imports the fix swaps, and importsInOrder what it writes for them.
const (
	importsOutOfOrder = "import zebra from 'zebra';\nimport alpha from 'alpha';\n"
	importsInOrder    = "// Dependencies - Third-party\nimport alpha from 'alpha';\nimport zebra from 'zebra';\n"
)

// organizedImportsRangeSection is imports out of order with a range about them. In each source, <open> stands for the
// comment that opens the range and <close> for the one that closes it.
type organizedImportsRangeSection struct{ name, source string }

// organizedImportsRangesAmongImports open or close a range somewhere the fix would move.
var organizedImportsRangesAmongImports = []organizedImportsRangeSection{
	{"opened and closed among the imports", "import react from 'react';\n<open>\n" +
		"import zebra from 'zebra';\n<close>\nimport mango from 'mango';\nimport alpha from 'alpha';\n"},
	{"opened among them and never closed", "import zebra from 'zebra';\n<open>\nimport alpha from 'alpha';\n"},
	{"opened above and closed among them", "<open>\nimport zebra from 'zebra';\n<close>\nimport alpha from 'alpha';\n"},
	{"opened among them and closed below", "import zebra from 'zebra';\n<open>\nimport alpha from 'alpha';\n<close>\n"},
	{"one inside the other", "// Dependencies - Third-party\n<open>\n/* eslint-disable other-rule */\n" +
		"import zebra from 'zebra';\n/* eslint-enable other-rule */\nimport alpha from 'alpha';\n<close>\n"},
	{"closed inside another that holds the section", "/* eslint-disable other-rule */\n<open>\n" +
		"import zebra from 'zebra';\n<close>\nimport alpha from 'alpha';\n/* eslint-enable other-rule */\n"},
	{"opened between two imports that merge", "// Dependencies - Third-party\nimport { a } from 'alpha';\n<open>\n" +
		"import { b } from 'alpha';\n"},
	{"closed between two imports that merge", "<open>\n// Dependencies - Third-party\n" +
		"import { a } from 'alpha';\n<close>\nimport { b } from 'alpha';\n"},
	{"opened on the line an import ends", "import zebra from 'zebra'; <open>\nimport alpha from 'alpha';\n"},
	{"closed on the line the last import ends", "<open>\nimport zebra from 'zebra';\n" +
		"import alpha from 'alpha'; <close>\n"},
	{"opened inside an import", "import {\n    <open>\n    zebra,\n} from 'zebra';\nimport alpha from 'alpha';\n"},
	{"opened under the header", "// Dependencies - Third-party\n<open>\n" + importsOutOfOrder},
}

// organizedImportsRangesAroundImports open and close outside the section, given as what stands above and below it.
var organizedImportsRangesAroundImports = []struct{ name, above, below string }{
	{"around the whole section", "<open>\n", "<close>\n"},
	{"opened above and never closed", "<open>\n\n", "\nexport const all = [alpha, zebra];\n"},
	{"opened and closed above", "<open>\n<close>\n", ""},
	{"closed above", "<close>\n\n", ""},
	{"opened below", "", "<open>\n"},
	{"opened above code above the section", "<open>\nexport const first = 1;\n", "<close>\n"},
}

// organizedImportsRangeSpellings are the comments that open and close a range, in every spelling and shape.
var organizedImportsRangeSpellings = []struct{ name, disable, enable string }{
	{"eslint", "/* eslint-disable some-rule */", "/* eslint-enable some-rule */"},
	{"cohere", "/* cohere-disable some-rule -- why */", "/* cohere-enable some-rule -- why */"},
	{"oxlint", "/* oxlint-disable some-rule */", "/* oxlint-enable some-rule */"},
	{"verify", "/* verify-disable some-rule */", "/* verify-enable some-rule */"},
	{"every rule", "/* eslint-disable */", "/* eslint-enable */"},
	{"on a block's second line", "/*\n * eslint-disable some-rule\n */", "/*\n * eslint-enable some-rule\n */"},
	// These do nothing until their reader writes them as block comments, as they are told to.
	{"in a line comment", "// eslint-disable some-rule", "// eslint-enable some-rule"},
}

// A range that opens or closes among the imports holds the fix back, since sorting could write its enable above its
// disable and leave the rule off for the rest of the file (#mzgpvt8). One that opens and closes outside the section
// covers all of it or none in any order, so the fix sorts the imports inside it and leaves the range where it was.
func TestConsistencyOrganizeImportsNeverMovesTheEndsOfARange(test *testing.T) {
	test.Parallel()
	for _, spelling := range organizedImportsRangeSpellings {
		written := strings.NewReplacer("<open>", spelling.disable, "<close>", spelling.enable)
		for _, section := range organizedImportsRangesAmongImports {
			test.Run(section.name+", "+spelling.name, func(test *testing.T) {
				test.Parallel()
				result := runOrganized(test, structureTree, written.Replace(section.source))
				rule_testing.ExpectFindings(test, result, "importsNotOrganized")
				rule_testing.ExpectNoRewrite(test, result.Diagnostics)
			})
		}
		for _, section := range organizedImportsRangesAroundImports {
			test.Run(section.name+", "+spelling.name, func(test *testing.T) {
				test.Parallel()
				above, below := written.Replace(section.above), written.Replace(section.below)
				expectOrganizedFix(test, organizedImportsFixCase{
					tree:   structureTree,
					source: above + importsOutOfOrder + below,
					fixed:  above + importsInOrder + below,
				})
			})
		}
	}
}

// Under a `'use client'` directive, the last block comment above the first import is written back above every import,
// so a range that opens there still holds the whole section. One in any other comment there travels with the first
// import.
func TestConsistencyOrganizeImportsReadsARangeUnderADirective(test *testing.T) {
	test.Parallel()
	const useClient = "'use client'; // Uses client-only features\n\n"
	const disable = "/* eslint-disable some-rule */\n"
	expectOrganizedFix(test, organizedImportsFixCase{
		tree:   structureTree,
		source: useClient + disable + importsOutOfOrder,
		fixed:  useClient + disable + "\n" + importsInOrder,
	})
	result := runOrganized(test, structureTree, useClient+disable+"/* About this file. */\n"+importsOutOfOrder)
	rule_testing.ExpectFindings(test, result, "importsNotOrganized")
	rule_testing.ExpectNoRewrite(test, result.Diagnostics)
}

// organizedImportsMisplacedSuppressions silence one line from a place the fix can't keep: written back, each would
// silence another line, or none.
var organizedImportsMisplacedSuppressions = []organizedImportsRangeSection{
	{"trailing the import before the one it silences",
		"import zebra from 'zebra'; // eslint-disable-next-line some-rule\nimport alpha from 'alpha';\n"},
	{"a TypeScript directive trailing the import before the one it silences",
		"import zebra from 'zebra'; // @ts-ignore\nimport alpha from 'alpha';\n"},
	{"for its own line, before the import on it",
		"/* eslint-disable-line some-rule */ import zebra from 'zebra';\nimport alpha from 'alpha';\n"},
	{"for the next line, before the import on its own",
		"/* eslint-disable-next-line some-rule */ import zebra from 'zebra';\nimport alpha from 'alpha';\n"},
	{"for the next line, before a later import on its own", "import zebra from 'zebra';\n" +
		"/* eslint-disable-next-line some-rule */ import alpha from 'alpha';\nimport mango from 'mango';\n"},
	{"for its own line, above an import",
		"import react from 'react';\n// eslint-disable-line some-rule\nimport alpha from 'alpha';\n"},
	{"over a blank line",
		"import zebra from 'zebra';\n// eslint-disable-next-line some-rule\n\nimport alpha from 'alpha';\n"},
	{"over a header", "import zebra from 'zebra';\n// eslint-disable-next-line some-rule\n// Dependencies - Local\n" +
		"import alpha from 'alpha';\n"},
	{"on one line with another comment",
		"import zebra from 'zebra';\n/* eslint-disable-next-line some-rule */ /* why */\nimport alpha from 'alpha';\n"},
	{"on one line with a header", "import zebra from 'zebra';\n" +
		"/* eslint-disable-next-line some-rule */ // Dependencies - Local\nimport alpha from 'alpha';\n"},
	{"above two imports on one line",
		"// Dependencies - Third-party\n// @ts-ignore\nimport zebra from 'zebra'; import alpha from 'alpha';\n"},
	{"after two imports on one line",
		"import zebra from 'zebra'; import alpha from 'alpha'; // eslint-disable-line some-rule\n"},
	{"inside an import, for the line after it",
		"import { zebra /* eslint-disable-next-line some-rule */ } from 'zebra';\nimport alpha from 'alpha';\n"},
	{"trailing a directive", "'use client'; // eslint-disable-line some-rule\n" + importsOutOfOrder},
	{"a block trailing a directive", "'use client'; /* eslint-disable-line some-rule */\n" + importsOutOfOrder},
	{"over a blank line under a directive",
		"'use client';\n/* eslint-disable-next-line some-rule */\n\n" + importsOutOfOrder},
}

// A comment that silences one line and stands where the fix can't keep it on that line holds the fix back (#mzgpvt8).
func TestConsistencyOrganizeImportsHoldsBackForASuppressionItCannotKeepOnItsLine(test *testing.T) {
	test.Parallel()
	for _, section := range organizedImportsMisplacedSuppressions {
		test.Run(section.name, func(test *testing.T) {
			test.Parallel()
			result := runOrganized(test, structureTree, section.source)
			rule_testing.ExpectFindings(test, result, "importsNotOrganized")
			rule_testing.ExpectNoRewrite(test, result.Diagnostics)
		})
	}
}

// Where the import carries its comment to the line under or beside it, the fix runs and the comment goes along.
func TestConsistencyOrganizeImportsCarriesASuppressionWithItsImport(test *testing.T) {
	test.Parallel()
	const header = "// Dependencies - Third-party\n"
	const alpha = "import alpha from 'alpha';\n"
	const stacked = "// eslint-disable-next-line some-rule\n// why\nimport {\n    zebra,\n} from 'zebra'; // z\n"
	const useClient = "'use client'; // Uses client-only features\n\n"
	for _, testCase := range []organizedImportsFixCase{
		{
			name:   "after its import",
			source: "import zebra from 'zebra'; // eslint-disable-line some-rule\n" + alpha,
			fixed:  header + alpha + "import zebra from 'zebra'; // eslint-disable-line some-rule\n",
		},
		{
			name:   "after another comment after its import",
			source: "import zebra from 'zebra'; /* why */ // eslint-disable-line some-rule\n" + alpha,
			fixed:  header + alpha + "import zebra from 'zebra'; /* why */ // eslint-disable-line some-rule\n",
		},
		{
			name:   "over a comment about the same import, with one trailing it",
			source: header + stacked + alpha,
			fixed:  header + alpha + stacked,
		},
		{
			name:   "inside its import",
			source: "import {\n    // eslint-disable-next-line some-rule\n    zebra,\n} from 'zebra';\n" + alpha,
			fixed: header + alpha +
				"import {\n    // eslint-disable-next-line some-rule\n    zebra,\n} from 'zebra';\n",
		},
		{
			name:   "inside its import, for its own line",
			source: "import { zebra /* eslint-disable-line some-rule */ } from 'zebra';\n" + alpha,
			fixed:  header + alpha + "import { zebra /* eslint-disable-line some-rule */ } from 'zebra';\n",
		},
		{
			name:   "in a block under a directive",
			source: "'use client';\n/* @ts-ignore */\n" + importsOutOfOrder,
			fixed:  useClient + header + alpha + "/* @ts-ignore */\nimport zebra from 'zebra';\n",
		},
		{
			name: "in a block under a directive and the file's description",
			source: "'use client';\n/* About this file. */\n/* eslint-disable-next-line some-rule */\n" +
				importsOutOfOrder,
			fixed: useClient + "/* About this file. */\n\n" + header + alpha +
				"/* eslint-disable-next-line some-rule */\nimport zebra from 'zebra';\n",
		},
		{
			name:   "in a block about the second import under a directive",
			source: "'use client';\nimport zebra from 'zebra';\n/* About alpha. */\n" + alpha,
			fixed:  useClient + header + "/* About alpha. */\n" + alpha + "import zebra from 'zebra';\n",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			testCase.tree = structureTree
			expectOrganizedFix(test, testCase)
		})
	}
}

// organizedImportsFileComments are every comment TypeScript reads for the whole file, above the first statement alone.
var organizedImportsFileComments = []string{
	"// @ts-nocheck\n",
	"// @ts-check\n",
	"/// @ts-nocheck\n",
	"/// <reference path=\"./Globals.d.ts\" />\n",
	"/// <reference types=\"node\" />\n",
	"/// <reference lib=\"dom\" />\n",
	"/** @jsx h */\n",
	"/** @jsxFrag Fragment */\n",
	"/** @jsxImportSource preact */\n",
	"/** @jsxRuntime classic */\n",
	"/*\n * How this file makes its elements.\n * @jsxImportSource preact\n */\n",
}

// A comment TypeScript reads for the whole file holds the fix back anywhere among the imports, whether it is read there
// or not, since sorting could end what it does or begin it (#vz89hr1). At the top of the file it stays, and the imports
// sort under it.
func TestConsistencyOrganizeImportsNeverMovesACommentForTheWholeFile(test *testing.T) {
	test.Parallel()
	const header = "// Dependencies - Third-party\n"
	const zebra = "import zebra from 'zebra';"
	const alpha = "import alpha from 'alpha';\n"
	for _, comment := range organizedImportsFileComments {
		for _, place := range []struct {
			name, source string
			isRead       bool
		}{
			{"between two imports that sort", zebra + "\n" + comment + alpha, false},
			{"between two that sort under a header", header + zebra + "\n" + comment + alpha, false},
			{"between two that merge",
				"import { a } from 'alpha';\n" + comment + "import { b } from 'alpha';\n", false},
			{"after an import on its line", zebra + " " + comment + alpha, false},
			{"the second comment after an import", zebra + " /* why */ " + comment + alpha, false},
			{"the second comment after the last import",
				zebra + "\n" + strings.TrimSuffix(alpha, "\n") + " /* why */ " + comment, false},
			{"the second comment after one of two that merge",
				"import { a } from 'alpha'; /* why */ " + comment + "import { b } from 'alpha';\n", false},
			{"under the header", header + comment + importsOutOfOrder, true},
		} {
			test.Run(place.name+", "+comment, func(test *testing.T) {
				test.Parallel()
				result := runOrganized(test, structureTree, place.source)
				if isRead := len(result.SourceFile.Pragmas) > 0; isRead != place.isRead {
					test.Fatalf("the compiler reads the comment: %t, want %t", isRead, place.isRead)
				}
				rule_testing.ExpectFindings(test, result, "importsNotOrganized")
				rule_testing.ExpectNoRewrite(test, result.Diagnostics)
			})
		}
		test.Run("at the top, "+comment, func(test *testing.T) {
			test.Parallel()
			expectOrganizedFix(test, organizedImportsFixCase{
				tree:   structureTree,
				source: comment + importsOutOfOrder,
				fixed:  comment + importsInOrder,
			})
		})
	}
}

// A comment that names one of those words where TypeScript reads none holds back nothing.
func TestConsistencyOrganizeImportsSortsAroundACommentTypeScriptNeverReads(test *testing.T) {
	test.Parallel()
	for _, comment := range []string{
		"/* @ts-nocheck */\n",
		"// @jsx h\n",
		"// see @ts-nocheck\n",
		"/** @jsxish h */\n",
		"// <reference types=\"node\" />\n",
	} {
		expectOrganizedFix(test, organizedImportsFixCase{
			tree:   structureTree,
			source: "import zebra from 'zebra';\n" + comment + "import alpha from 'alpha';\n",
			fixed: "// Dependencies - Third-party\n" + comment +
				"import alpha from 'alpha';\nimport zebra from 'zebra';\n",
		})
	}
}
