package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// organizedText is a source with the fix the rule offers written in, or as it was when it offers none, and how many
// findings there are. The source is parsed as it is given, with no program and nothing trimmed, since what these rows
// are about is what a file's first bytes and line endings are. A byte order mark it opens with is no part of the text
// the rule reads and its fix counts in, and stays where it is.
func organizedText(test *testing.T, fileName string, source string) (organized string, findings int) {
	test.Helper()
	result := rule_testing.Run(test, ConsistencyRequireOrganizedImports, fileName, source)
	organized = result.SourceFile.Text()
	mark := strings.TrimSuffix(source, organized)
	for _, diagnostic := range result.Diagnostics {
		for _, fix := range diagnostic.Fixes {
			organized = organized[:fix.Range.Pos()] + fix.Text + organized[fix.Range.End():]
		}
	}
	return mark + organized, len(result.Diagnostics)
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
		sources = append(sources, suppression.comment+importsOutOfOrder, suppression.comment+"\n"+importsOutOfOrder,
			"import { a } from 'alpha';\n"+suppression.comment+"import { b } from 'alpha';\n")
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

// withWindowsLineEndings is a source of line feeds as an editor on Windows writes it.
func withWindowsLineEndings(source string) string {
	return strings.ReplaceAll(source, "\n", "\r\n")
}

// A file with Windows line endings is reported and fixed as the same file with line feeds, and has none of those after
// (#m0rfag6).
func TestConsistencyOrganizeImportsKeepsWindowsLineEndings(test *testing.T) {
	test.Parallel()
	expectTheSameAsWritten(test, withWindowsLineEndings)
}

// Both at once is how some editors on Windows write every file.
func TestConsistencyOrganizeImportsKeepsWindowsLineEndingsUnderAByteOrderMark(test *testing.T) {
	test.Parallel()
	expectTheSameAsWritten(test, func(source string) string { return "\ufeff" + withWindowsLineEndings(source) })
}

// The smallest files of each kind, written out, with a directive and without (#m0rfag6).
func TestConsistencyOrganizeImportsWritesAWindowsFile(test *testing.T) {
	test.Parallel()
	const directive = "'use client'; // Uses client-only features\r\n\r\n"
	const inOrder = "// Dependencies - Local\r\nimport { apple } from './Apple';\r\nimport { zebra } from './Zebra';\r\n"
	const outOfOrder = "import { zebra } from './Zebra';\r\nimport { apple } from './Apple';\r\n"
	const rest = "\r\nexport const all = [apple, zebra];\r\n"
	for source, want := range map[string]string{
		inOrder + rest:                                 inOrder + rest,
		directive + inOrder + rest:                     directive + inOrder + rest,
		outOfOrder + rest:                              inOrder + rest,
		"'use client';\r\n" + outOfOrder + rest:        directive + inOrder + rest,
		"'use client';\r\n\r\n" + inOrder + rest:       directive + inOrder + rest,
		strings.TrimSuffix(inOrder, "\r\n"):            inOrder,
		"\r\n// About this file.\r\n\r\n" + outOfOrder: "\r\n// About this file.\r\n\r\n" + inOrder,
	} {
		for _, fileName := range organizedFileNames {
			got, findings := organizedText(test, fileName, source)
			if got != want || findings > 1 || (findings == 0) != (source == want) {
				test.Errorf("%q has %d findings and comes to\n%q, want\n%q", source, findings, got, want)
			}
		}
	}
}

// Line endings of both kinds in one file are no finding of this rule's. A fix writes those of the file's first line
// (#m0rfag6).
func TestConsistencyOrganizeImportsWritesTheLineEndingsOfTheFirstLine(test *testing.T) {
	test.Parallel()
	for source, want := range map[string]string{
		"// Dependencies - Local\r\nimport { a } from './A';\nimport { b } from './B';\r\n":        "",
		"// Dependencies - Local\nimport { a } from './A';\r\nimport {\r\n    b,\n} from './B';\n": "",
		"// One.\r\n\nimport { b } from './B';\nimport { a } from './A';\n": "// One.\r\n\n" +
			"// Dependencies - Local\r\nimport { a } from './A';\r\nimport { b } from './B';\r\n",
		"// One.\n\r\nimport { b } from './B';\r\n/* Two.\r\n */\r\nimport { a } from './A';\r\n": "// One.\n\r\n" +
			"// Dependencies - Local\n/* Two.\n */\nimport { a } from './A';\nimport { b } from './B';\n",
	} {
		wantFindings := 1
		if want == "" {
			want, wantFindings = source, 0
		}
		for _, fileName := range organizedFileNames {
			if got, findings := organizedText(test, fileName, source); got != want || findings != wantFindings {
				test.Errorf("%q has %d findings and comes to\n%q, want %d and\n%q", source, findings, got,
					wantFindings, want)
			}
		}
	}
}

// A comment behind a blank outside ASCII is a comment like any other, so the fix writes it back (#syjdn97).
func TestConsistencyOrganizeImportsKeepsACommentBehindAnyBlank(test *testing.T) {
	test.Parallel()
	for name, blank := range map[string]string{
		"a no-break space":         "\u00a0",
		"an ideographic space":     "\u3000",
		"a byte order mark within": "\ufeff",
		"a zero width space":       "\u200b",
		"a next line character":    "\u0085",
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
