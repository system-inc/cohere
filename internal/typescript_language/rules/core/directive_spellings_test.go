package core

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// directiveSpellingsFile is where these rows pretend to live.
const directiveSpellingsFile = "/repository/source/DirectiveSpellings.ts"

// directivesNaming is every form of a disable or enable comment that names a rule, in each spelling cohere honors.
func directivesNaming(ruleName string) []string {
	written := []string{}
	for _, tool := range []string{"cohere", "verify", "eslint", "oxlint"} {
		for _, form := range []string{
			"// ?-disable-line #", "// ?-disable-line # -- why", "/* ?-disable-line # */", "//\u00a0?-disable-line #",
			"// ?-disable-next-line #", "/* ?-disable-next-line # */", "/* ?-disable # */", "/* ?-enable # */",
			"/*\n * ?-disable-next-line # -- why\n */", "// ?-disable #", "// ?-enable #",
		} {
			written = append(written, strings.NewReplacer("?", tool, "#", ruleName).Replace(form))
		}
	}
	return written
}

// proseNaming is comments that only look like a directive, each with a rule's name in it.
func proseNaming(ruleName string) []string {
	return []string{
		"// we use cohere-disable-line " + ruleName, "// cohere-disabled " + ruleName,
		"/* verify-disable-lines " + ruleName + " */", "// cohere disable-line " + ruleName, "// coherent " + ruleName,
		"// cohere-disable is no way to answer " + ruleName,
	}
}

func TestNoInlineCommentsSparesADirectiveInEverySpelling(test *testing.T) {
	test.Parallel()
	for _, comment := range directivesNaming("no-debugger") {
		test.Run(comment, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.Run(test, NoInlineComments, directiveSpellingsFile,
				"var a = 1; "+comment+"\n"))
		})
	}
	for _, comment := range proseNaming("no-debugger") {
		test.Run(comment, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.Run(test, NoInlineComments, directiveSpellingsFile,
				"var a = 1; "+comment+"\n"), "unexpectedInlineComment")
		})
	}
}

func TestNoWarningCommentsSparesADirectiveThatNamesItInEverySpelling(test *testing.T) {
	test.Parallel()
	options := NoWarningCommentsOptions{Terms: []string{"no-"}, Location: NoWarningCommentsAnywhere}
	run := func(test *testing.T, comment string) rule_testing.Result {
		test.Helper()
		return rule_testing.RunWithOptions(test, NoWarningComments, directiveSpellingsFile,
			comment+"\nvar a = 1;\n", options)
	}
	for _, comment := range directivesNaming("no-warning-comments") {
		test.Run(comment, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, run(test, comment))
		})
	}
	for _, comment := range append(proseNaming("no-warning-comments"), directivesNaming("no-debugger")...) {
		test.Run(comment, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, run(test, comment), "unexpectedComment")
		})
	}
}

func TestNoFallthroughTakesNoDirectiveForAnExcuseInAnySpelling(test *testing.T) {
	test.Parallel()
	options := NoFallthroughOptions{CommentPattern: "no-fallthrough"}
	run := func(test *testing.T, comment string) rule_testing.Result {
		test.Helper()
		return rule_testing.RunWithOptions(test, NoFallthrough, directiveSpellingsFile,
			"switch (foo) { case 0: a();\n"+comment+"\ncase 1: b(); }", options)
	}
	for _, comment := range directivesNaming("no-fallthrough") {
		test.Run(comment, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, run(test, comment), "case")
		})
	}
	for _, comment := range proseNaming("no-fallthrough") {
		test.Run(comment, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, run(test, comment))
		})
	}
}
