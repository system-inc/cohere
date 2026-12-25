package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// organizedText is a source with the fix the rule offers written in, or as it was when it offers none, and how many
// findings there are. The source is parsed as it is given, with no program and nothing trimmed, since what these rows
// are about is what a file's first bytes and line endings are.
func organizedText(test *testing.T, fileName string, source string) (organized string, findings int) {
	test.Helper()
	result := rule_testing.Run(test, ConsistencyRequireOrganizedImports, fileName, source)
	organized = source
	for _, diagnostic := range result.Diagnostics {
		for _, fix := range diagnostic.Fixes {
			organized = organized[:fix.Range.Pos()] + fix.Text + organized[fix.Range.End():]
		}
	}
	return organized, len(result.Diagnostics)
}

// organizedFileNames are a file whose comments are found from its nodes' places, and one whose comments are found from
// its whole tree (comments.All).
var organizedFileNames = []string{"/repository/app/Thing.ts", "/repository/app/Thing.tsx"}

// organizedImportsSources is every source of this rule's tables, and the comments in every place around two imports.
func organizedImportsSources() []string {
	sources := []string{}
	for _, testCase := range organizedImportsFiringCases {
		sources = append(sources, testCase.source)
	}
	for _, testCase := range organizedImportsSilentCases {
		sources = append(sources, testCase.source)
	}
	for _, testCases := range [][]organizedImportsFixCase{
		organizedImportsFixCases, organizedImportsMergeCases, organizedImportsBarrierCases,
	} {
		for _, testCase := range testCases {
			sources = append(sources, testCase.source, testCase.fixed)
		}
	}
	for _, testCase := range organizedImportsUnfixableCases {
		sources = append(sources, testCase.source)
	}
	for _, sections := range [][]organizedImportsRangeSection{
		organizedImportsRangesAmongImports, organizedImportsMisplacedSuppressions, organizedImportsUnplacedComments,
	} {
		for _, section := range sections {
			sources = append(sources, section.source)
		}
	}
	for _, suppression := range organizedImportsSuppressions() {
		for _, gap := range []string{"\n", "\n\n"} {
			sources = append(sources, suppression.comment+gap+importsOutOfOrder)
		}
	}
	for _, preamble := range organizedImportsCommentPlaces.preambles {
		for _, pair := range organizedImportsPairs {
			sources = append(sources, commentedSections(preamble, pair)...)
		}
	}
	return sources
}

// expectTheSameAsWritten expects each source, written another way, to be reported as it is itself, and fixed to what
// its own fix comes to, written that way.
func expectTheSameAsWritten(test *testing.T, written func(source string) string) {
	test.Helper()
	for _, fileName := range organizedFileNames {
		test.Run(fileName, func(test *testing.T) {
			test.Parallel()
			reported, fixed := 0, 0
			for _, source := range organizedImportsSources() {
				organized, findings := organizedText(test, fileName, source)
				got, gotFindings := organizedText(test, fileName, written(source))
				if gotFindings != findings || got != written(organized) {
					test.Fatalf("%q has %d findings and comes to\n%q, want %d and\n%q", written(source), gotFindings,
						got, findings, written(organized))
				}
				reported += findings
				if organized != source {
					fixed++
				}
			}
			if reported == 0 || fixed == 0 {
				test.Errorf("%d sources are reported and %d fixed, so nothing here says anything", reported, fixed)
			}
		})
	}
}

// A file that opens with a byte order mark is reported and fixed as the same file without one, and keeps its mark
// (#syjdn97).
func TestConsistencyOrganizeImportsReadsPastAByteOrderMark(test *testing.T) {
	test.Parallel()
	expectTheSameAsWritten(test, func(source string) string { return "\ufeff" + source })
}

// A comment behind a blank outside ASCII is a comment like any other, so the fix writes it back (#syjdn97).
func TestConsistencyOrganizeImportsKeepsACommentBehindAnyBlank(test *testing.T) {
	test.Parallel()
	for name, blank := range map[string]string{
		"a no-break space":         "\u00a0",
		"an ideographic space":     "\u3000",
		"a byte order mark within": "\ufeff",
		"two of them":              "\u00a0 \u2003",
	} {
		for _, source := range []string{
			"// Dependencies - Third-party\nimport zebra from 'zebra';\n?// note\nimport alpha from 'alpha';\n",
			"// Dependencies - Third-party\nimport zebra from 'zebra';?// note\nimport alpha from 'alpha';\n",
			"import zebra from 'zebra';?/* note */\nimport alpha from 'alpha';?/* other */ // more\n",
			"?// Dependencies - Third-party\nimport zebra from 'zebra';\n?import alpha from 'alpha';\n",
			"?// eslint-disable-next-line some-rule\nimport zebra from 'zebra';\nimport alpha from 'alpha';\n",
			"'use client';\n?// note\nimport zebra from 'zebra';\n?/* other */?import alpha from 'alpha';\n",
			"'use client';?// note\nimport zebra from 'zebra';\nimport alpha from 'alpha';\n",
		} {
			for _, fileName := range organizedFileNames {
				test.Run(name+", "+fileName+", "+source, func(test *testing.T) {
					test.Parallel()
					want, _ := organizedText(test, fileName, strings.ReplaceAll(source, "?", " "))
					got, findings := organizedText(test, fileName, strings.ReplaceAll(source, "?", blank))
					// A blank left in the file is one the fix had no business with, above the section or in a file
					// it leaves alone.
					if strings.ReplaceAll(got, blank, " ") != want || findings != 1 {
						test.Errorf("%d findings, and the file comes to\n%q, want 1 and\n%q", findings, got, want)
					}
				})
			}
		}
	}
}
