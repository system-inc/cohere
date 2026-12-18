package nexus

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

func TestBoundaryNoInternalImportFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		source   string
		wantId   string
	}{
		{
			"aliased reach into internal",
			"/repo/libraries/structure/source/Thing.ts",
			"import { Detail } from '@structure/source/widget/internal/Detail';\n",
			"aliasedInternal",
		},
		{
			"relative reach from a sibling folder",
			"/repo/source/other/Thing.ts",
			"import { Detail } from '../widget/internal/Detail';\n",
			"outsideInternal",
		},
		{
			"require reaching in from outside",
			"/repo/source/other/Thing.ts",
			"const detail = require('../widget/internal/Detail');\n",
			"outsideInternal",
		},
		{
			"dynamic import reaching in from outside",
			"/repo/source/other/Thing.ts",
			"const detail = import('../widget/internal/Detail');\n",
			"outsideInternal",
		},
		{
			// The innermost internal owns the file, so the outer folder is still outside it.
			"nested internal is owned by the inner one",
			"/repo/source/widget/internal/Thing.ts",
			"import { Detail } from './deep/internal/Detail';\n",
			"outsideInternal",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, BoundaryNoInternalImport, testCase.fileName, testCase.source)
			rule_testing.ExpectFindings(test, result, testCase.wantId)
		})
	}
}

func TestBoundaryNoInternalImportStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		source   string
	}{
		{
			"the owning folder may reach in",
			"/repo/source/widget/Thing.ts",
			"import { Detail } from './internal/Detail';\n",
		},
		{
			"a file below the owning folder may reach in",
			"/repo/source/widget/nested/Thing.ts",
			"import { Detail } from '../internal/Detail';\n",
		},
		{
			"a file already inside internal may reach its siblings",
			"/repo/source/widget/internal/Thing.ts",
			"import { Detail } from './Detail';\n",
		},
		{
			"an ordinary import naming no internal folder",
			"/repo/source/other/Thing.ts",
			"import { Thing } from '../widget/Thing';\n",
		},
		// These two are the discriminating cases. A substring match would flag both, and a rule
		// that fires on a word merely containing the one it guards is worse than no rule: the fix
		// a reader is asked to make does not exist.
		{
			"a folder whose name merely contains internal",
			"/repo/source/other/Thing.ts",
			"import { format } from '../internationalization/Format';\n",
		},
		{
			"an aliased path with internal inside a longer segment",
			"/repo/libraries/structure/source/Thing.ts",
			"import { format } from '@structure/source/internationalization/Format';\n",
		},
		{
			"a computed dynamic import has no specifier to judge",
			"/repo/source/other/Thing.ts",
			"const detail = import(somePath);\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, BoundaryNoInternalImport, testCase.fileName, testCase.source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// A finding has to land on the line the author can suppress. A node's Pos() includes its leading
// trivia, so reporting the declaration anchors the finding at the first comment above the import,
// where no `eslint-disable-next-line` can reach it.
func TestBoundaryNoInternalImportReportsAtTheSpecifier(test *testing.T) {
	test.Parallel()

	sourceText := "// Dependencies\n// a second comment\nimport { Detail } from '../widget/internal/Detail';\\n"

	result := rule_testing.Run(test, BoundaryNoInternalImport, "/repo/source/other/Thing.ts", sourceText)
	if len(result.Diagnostics) == 0 {
		test.Fatalf("expected a finding, got none")
	}

	line, _ := scanner.GetECMALineAndByteOffsetOfPosition(result.SourceFile, result.Diagnostics[0].Range.Pos())
	const importLine = 2 // zero-based, so the third line
	if line != importLine {
		test.Fatalf("expected the finding on the import line (%d), got line %d", importLine+1, line+1)
	}
}

// The rule looks for the internal folder in the target's path relative to the project root, and judges the same
// wherever the project sits (#cqzwpnc): a folder named internal above the root is no folder of the project's. Its
// last row is why the path keeps a climb out of the root rather than reading it from the root alone: a specifier
// that climbs out resolves against the real folders above the root, where a path from the root has none to climb
// into, and `../../x/internal/Y` from the root's own `x` folder is another tree's internal folder, not this one's.
func TestBoundaryNoInternalImportJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		source   string
		wantIds  []string
	}{
		{"a sibling reaching in", "/source/other/Thing.ts", "import { Detail } from '../widget/internal/Detail';\n",
			[]string{"outsideInternal"}},
		{"the owner reaching in", "/source/widget/Thing.ts", "import { Detail } from './internal/Detail';\n", nil},
		{"a name holding internal that is no folder", "/source/Thing.ts",
			"import { Helper } from './internalized/Helper';\n", nil},
		{"a reach out of the root into an internal folder beside it, which the root's parent owns", "/x/Thing.ts",
			"import { Detail } from '../../internal/Detail';\n", nil},
		{"a reach out of the root into another tree's internal folder", "/x/Thing.ts",
			"import { Detail } from '../../x/internal/Detail';\n", []string{"outsideInternal"}},
	}
	for _, projectRoot := range []string{"/work/project", "/work/internal/project"} {
		for _, testCase := range cases {
			test.Run(strings.ReplaceAll(strings.Trim(projectRoot, "/"), "/", "-")+" "+testCase.name,
				func(test *testing.T) {
					test.Parallel()
					result := rule_testing.RunUnderRoot(test, BoundaryNoInternalImport, projectRoot,
						projectRoot+testCase.fileName, testCase.source, rule.Given[rule.NoOptions]{})
					rule_testing.ExpectFindings(test, result, testCase.wantIds...)
				})
		}
	}
}
