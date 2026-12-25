package registry

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A rule about comments says nothing of the same words where they are the text of a page, and so never rewrites them.
// Each row's words are a finding as a comment, or the silence over the page would prove nothing.
func TestRulesReadNoCommentInPageText(test *testing.T) {
	test.Parallel()
	const code = "export function run() {\n    WORDS\n    work();\n}\n"
	const page = "export const page = (\n    <p>\n        WORDS\n        <b />\n    </p>\n);\n"
	for _, fixture := range []struct{ ruleName, words string }{
		// These write a fix or a suggestion from the comment.
		{"nexus/consistency-no-single-line-jsdoc", "/** Opens the door. */"},
		{"nexus/consistency-no-long-line-comment", "// one\n// two\n// three\n// four\n// five\n// six"},
		{"@typescript-eslint/ban-tslint-comment", "/* tslint:disable */"},
		{"@typescript-eslint/ban-tslint-comment", "// tslint:disable-next-line"},
		{"@typescript-eslint/ban-ts-comment", "// @ts-ignore"},

		// These report it.
		{"nexus/consistency-no-warning-comment", "// TODO: open the door"},
		{"nexus/consistency-no-shouting", "// NEVER open the door"},
		{"no-warning-comments", "// todo: open the door"},
		{"@eslint-community/eslint-comments/require-description", "/* eslint-disable no-var */"},
	} {
		test.Run(fixture.ruleName+" "+fixture.words, func(test *testing.T) {
			test.Parallel()
			entries := All()
			index := slices.IndexFunc(entries, func(entry rule.Entry) bool { return entry.Name == fixture.ruleName })
			if index < 0 {
				test.Fatal("no such rule")
			}
			findings := func(source string) int {
				words := strings.ReplaceAll(source, "WORDS", fixture.words)
				return len(rule_testing.RunBound(test, entries[index].Unconfigured, "/project/source/View.tsx", words).
					Diagnostics)
			}
			if findings(code) == 0 {
				test.Error("the words aren't reported as a comment, so this proves nothing")
			}
			if count := findings(page); count != 0 {
				test.Errorf("%d findings over the words as the text of a page", count)
			}
		})
	}
}
