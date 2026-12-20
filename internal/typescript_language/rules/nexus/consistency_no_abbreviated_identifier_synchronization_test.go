package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// `sync` stands in for synchronize, synchronous or synchronization, and only its author knows which (#h8xahnf), so a
// name holding it is told all three with no fix. A library's `...Sync` API and an External type's key are spellings
// someone outside the project chose, and keep them through the allowances every word has. Each row names the text every
// finding covers, in order, and the message the first one carries.
func TestConsistencyNoAbbreviatedIdentifierAsksWhichSynchronizationWordIsMeant(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
		message      string
	}{
		{
			"a Sync segment names all three meanings",
			"export const healthDataSyncEnabled = true;\n",
			[]string{"healthDataSyncEnabled"},
			`Use "healthDataSynchronizeEnabled", "healthDataSynchronousEnabled" or ` +
				`"healthDataSynchronizationEnabled", whichever it means.`,
		},
		{
			"a sync prefix names all three meanings",
			"export const syncState = 1;\n",
			[]string{"syncState"},
			`Use "synchronizeState", "synchronousState" or "synchronizationState", whichever it means.`,
		},
		// Calling a library's API declares nothing, so its spelling is never judged.
		{
			"a library's readFileSync called",
			"import * as fs from 'node:fs';\nexport const text = fs.readFileSync('notes.txt', 'utf8');\n",
			nil,
			"",
		},
		// Each form needs a word boundary after `sync` and no capital before it.
		{
			"words that hold sync's letters",
			"export const synchronize = 1;\nexport const isSynchronous = 2;\nexport const synchronizationState = 3;\n" +
				"export const isAsync = 4;\nexport const asynchronousValue = 5;\n",
			nil,
			"",
		},
		// An outside service's `syncEnabled` keeps its spelling, and the project's own is judged at its declaration.
		{
			"a sync key of an External interface",
			`interface DeviceExternalInterface { syncEnabled: boolean } ` +
				`export const device: DeviceExternalInterface = { syncEnabled: true };`,
			nil,
			"",
		},
		{
			"control, a sync key of the project's own interface",
			`interface DeviceShape { syncEnabled: boolean } export const device: DeviceShape = { syncEnabled: true };`,
			[]string{"syncEnabled"},
			`Use "synchronizeEnabled", "synchronousEnabled" or "synchronizationEnabled", whichever it means.`,
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				abbreviatedExternalContractFiles(testCase.source),
				"subject.ts",
			)
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
				if len(diagnostic.Fixes) != 0 {
					test.Errorf("a word with three meanings offered a fix at %q", covered[len(covered)-1])
				}
			}
			if strings.Join(covered, ",") != strings.Join(testCase.want, ",") {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
			if testCase.message == "" {
				return
			}
			description := result.Diagnostics[0].Message.Description
			if !strings.Contains(description, testCase.message) {
				test.Errorf("expected the message to contain %q, got %q", testCase.message, description)
			}
		})
	}
}
