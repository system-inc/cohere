package structure

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// expectOnlyTheImportsSorted expects a file with these lines above its imports to be quiet in order, and out of order
// to be fixed with the lines as they were.
func expectOnlyTheImportsSorted(test *testing.T, above string) {
	test.Helper()
	rule_testing.ExpectClean(test, runOrganized(test, structureTree, above+importsInOrder))
	expectOrganizedFix(test, organizedImportsFixCase{
		tree:   structureTree,
		source: above + importsOutOfOrder,
		fixed:  above + importsInOrder,
	})
}

// directiveOrders are the ways to write two or three of the directives, each once.
func directiveOrders() [][]string {
	directives := []string{"use client", "use server", "use no memo", "use strict", "use cache"}
	orders := [][]string{}
	for _, first := range directives {
		for _, second := range directives {
			if second == first {
				continue
			}
			orders = append(orders, []string{first, second})
			for _, third := range directives {
				if third != first && third != second {
					orders = append(orders, []string{first, second, third})
				}
			}
		}
	}
	return orders
}

// Every directive above the imports stays, in the order it had, with the comments on it and between (#bwnqw0e).
func TestConsistencyOrganizeImportsKeepsEveryDirective(test *testing.T) {
	test.Parallel()
	for _, order := range directiveOrders() {
		for name, layout := range map[string]string{
			"one on each line":           "'?';\n",
			"with a comment on each":     "'?'; // why ?\n",
			"with a block on each":       "'?'; /* why ? */\n",
			"with a comment above each":  "// why ?\n'?';\n",
			"with a comment inside each": "'?' /* why ? */;\n",
			"with a comment below each":  "'?';\n\n// why ?\n",
			"in double quotes":           "\"?\"\n",
		} {
			test.Run(strings.Join(order, ", ")+", "+name, func(test *testing.T) {
				test.Parallel()
				above := ""
				for _, directive := range order {
					above += strings.ReplaceAll(layout, "?", directive)
				}
				expectOnlyTheImportsSorted(test, above)
				expectOnlyTheImportsSorted(test, above+"\n")
				expectOnlyTheImportsSorted(test, above+"\n/* About this file. */\n\n")
			})
		}
	}
}

// Code above the first import stays there, and the imports under it sort, with a directive above it as with none
// (#bwnqw0e).
func TestConsistencyOrganizeImportsKeepsCodeAboveTheImports(test *testing.T) {
	test.Parallel()
	for _, code := range []string{
		"globalThis.ready = true;\n",
		"globalThis.ready = true; // why\n",
		"// why\nglobalThis.ready = true;\n\n",
		"const first = 1;\nconst second = 2;\n",
		"export function first() {\n    return 1;\n}\n",
		"export * from './Other';\n",
		"export {};\n",
		"import other = require('other');\n",
		"declare global {\n    var ready: boolean;\n}\n",
		"type First = 1;\n",
		"('use no memo');\n",
		"'use no memo' as string;\n",
		"`use no memo`;\n",
		"'use no memo';\nglobalThis.ready = true;\n",
		"globalThis.ready = true;\n'use no memo';\n",
		";\n",
	} {
		for _, directive := range []string{"", "'use client';\n", "'use server';\n", "'use client'; // why\n",
			"'use client'; // Uses client-only features\n\n"} {
			test.Run(directive+code, func(test *testing.T) {
				test.Parallel()
				expectOnlyTheImportsSorted(test, directive+code)
			})
		}
	}
}

// The comments under a directive and above every header are about the file, and stay there as they were written
// (#bwnqw0e). The fix puts one blank line under them.
func TestConsistencyOrganizeImportsKeepsTheNotesUnderADirective(test *testing.T) {
	test.Parallel()
	const useClient = "'use client'; // Uses client-only features\n\n"
	asServer := strings.NewReplacer("use client", "use server", "client-only", "server-only").Replace
	for _, notes := range []string{
		"// About this file.\n",
		"// About this file.\n// And more.\n",
		"// About this file.\n\n// A second note.\n",
		"/* About this file. */\n",
		"/* A license. */\n\n/* About this file. */\n",
		"/* A license. */\n// About this file.\n",
		"// About this file.\n// Uses client-only features\n// And more.\n",
		"/* eslint-disable some-rule */\n/* About this file. */\n",
		"/* eslint-disable some-rule */\n/* eslint-disable other-rule */\n",
		"/* eslint-disable some-rule */\n// About this file.\n/* eslint-enable some-rule */\n",
		"// @ts-nocheck\n",
		"/** @jsx h */\n",
	} {
		test.Run(notes, func(test *testing.T) {
			test.Parallel()
			expectOnlyTheImportsSorted(test, useClient+notes+"\n")
			expectOnlyTheImportsSorted(test, asServer(useClient+notes)+"\n")
			header, _, _ := strings.Cut(importsInOrder, "\n")
			for _, source := range []string{
				useClient + notes + importsOutOfOrder,
				useClient + notes + "\n" + header + "\n" + importsOutOfOrder,
				useClient + notes + header + "\n" + importsOutOfOrder,
				"'use client';\n" + notes + "\n\n" + importsOutOfOrder,
				"'use client';\n// Uses client-only features\n" + notes + importsOutOfOrder,
				useClient + notes + "// Uses client-only features\n" + importsOutOfOrder,
			} {
				fixed := useClient + notes + "\n" + importsInOrder
				expectOrganizedFix(test, organizedImportsFixCase{tree: structureTree, source: source, fixed: fixed})
				expectOrganizedFix(test, organizedImportsFixCase{
					tree:   structureTree,
					source: asServer(source),
					fixed:  asServer(fixed),
				})
			}
		})
	}
}

// Under a directive, the comments for one line right above the first import go along with it, and a note above them
// stays (#bwnqw0e).
func TestConsistencyOrganizeImportsPartsANoteFromASuppressionUnderADirective(test *testing.T) {
	test.Parallel()
	const useClient = "'use client'; // Uses client-only features\n\n"
	const header = "// Dependencies - Third-party\n"
	for _, stack := range []string{
		"// eslint-disable-next-line some-rule\n",
		"/* eslint-disable-next-line some-rule */\n",
		"// @ts-ignore\n",
		"/* @ts-expect-error why */\n",
		"/* eslint-disable-next-line some-rule */\n/* @ts-ignore */\n",
		"// @ts-ignore\n// eslint-disable-next-line some-rule\n",
	} {
		for _, note := range []string{"", "// About this file.\n", "/* About this file. */\n"} {
			test.Run(note+stack, func(test *testing.T) {
				test.Parallel()
				top := note
				if note != "" {
					top += "\n"
				}
				expectOrganizedFix(test, organizedImportsFixCase{
					tree:   structureTree,
					source: "'use client';\n" + note + stack + importsOutOfOrder,
					fixed: useClient + top + header + "import alpha from 'alpha';\n" +
						stack + "import zebra from 'zebra';\n",
				})
			})
		}
		for name, source := range map[string]string{
			"over a note":       useClient + stack + "// About this file.\n" + importsOutOfOrder,
			"over a header":     useClient + stack + header + importsOutOfOrder,
			"over a blank line": useClient + stack + "\n" + importsOutOfOrder,
		} {
			test.Run(name+", "+stack, func(test *testing.T) {
				test.Parallel()
				result := runOrganized(test, structureTree, source)
				rule_testing.ExpectFindings(test, result, "importsNotOrganized")
				rule_testing.ExpectNoRewrite(test, result.Diagnostics)
			})
		}
	}
}
