package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/directives"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// organizedImportsComment is a comment beside imports, with its line ending.
type organizedImportsComment struct{ name, comment string }

// organizedImportsSuppressions is every shape a comment that silences a check is written in, and every spelling of a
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
		{"a range", "/* eslint-disable some-rule */\n"},
		{"a range on a block's second line", "/*\n * eslint-disable some-rule\n */\n"},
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
	{"a range in a line comment", "// eslint-disable some-rule\n"},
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
