package structure

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// The fix asks of every statement in the span it replaces, whoever drew the span: this one is drawn by hand from the
// top of the file, over code the rendering has no place for (#bwnqw0e).
func TestConsistencyOrganizeImportsNeverReplacesAStatementItDoesNotWrite(test *testing.T) {
	test.Parallel()
	const imports = "import zebra from 'zebra';\nimport alpha from 'alpha';"
	for _, testCase := range []struct {
		name, above, below string
		loses              bool
	}{
		{"imports alone", "", "", false},
		{"the directive it writes", "'use client';\n", "", false},
		{"a second directive", "'use client';\n'use no memo';\n", "", true},
		{"code under the directive", "'use client';\nglobalThis.ready = true;\n", "", true},
		{"an export", "'use client';\nexport * from './Other';\n", "", true},
		{"code after the last import", "", " console.info(alpha);\n", false},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			source := testCase.above + imports + testCase.below
			sourceFile := runOrganized(test, structureTree, source).SourceFile
			section := organizedImportSection{
				importsStart: len(testCase.above),
				sectionEnd:   len(testCase.above + imports),
			}
			if first := sourceFile.Statements.Nodes[0]; first.Kind == ast.KindExpressionStatement {
				section.directiveNode = first
			}
			if loses := losesAStatement(sourceFile, section); loses != testCase.loses {
				test.Fatalf("losesAStatement = %v over\n%s", loses, source)
			}
		})
	}
}
