package structure

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestAnUnwrappedMemoTakesItsSilencedImportOut: the fix that unwraps a memo and takes out the import nothing uses any
// more is made, and leaves the disable comment behind that import nothing to silence.
func TestAnUnwrappedMemoTakesItsSilencedImportOut(test *testing.T) {
	test.Parallel()
	const source = "import { useMemo } from 'react'; // cohere-disable-line nexus/swept-word -- kept\n" +
		"export function Receipt(properties: { base: number }) {\n" +
		"    const scale = useMemo((): number => properties.base * 2, [properties.base]);\n" +
		"    return <p>{scale}</p>;\n}\n"
	rule_testing.ExpectSilencedCode(test, rule_testing.RunTypedFiles(test, ReactHookNoRedundantMemoization,
		redundantMemoizationFilesOf(redundantMemoizationRows[0].configuration, source), compilerBailoutSubject),
		"import", "made: gone")
}
