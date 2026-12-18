package nexus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const baseLibraryFile = "/repo/libraries/base/source/Thing.ts"

// libraryRootFile is a file of a library checked from its own root, where no vendored directory
// names it as the library's.
const libraryRootFile = "/repo/source/services/Thing.ts"

var baseLibraryOptions = BoundaryNoProjectImportOptions{
	LibraryDirectory: "/libraries/base/",
	Allowed:          []string{"@project/Project"},
}

// bareAllowingProject is the bare form with one allowed specifier: no directory, so the whole
// project is the library.
var bareAllowingProject = BoundaryNoProjectImportOptions{Allowed: []string{"@project/Project"}}

func TestBoundaryNoProjectImportFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{"static import", "import { helper } from '@project/source/Helper';\n"},
		{"require", "const helper = require('@project/source/Helper');\n"},
		{"dynamic import", "const helper = import('@project/source/Helper');\n"},
		// A whitelist entry admits exactly itself. If it matched by prefix, a file added beside
		// the approved one would be admitted without anyone approving it.
		{"near miss on whitelist", "import { secret } from '@project/ProjectSecret';\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(
				test,
				BoundaryNoProjectImport,
				baseLibraryFile,
				testCase.source,
				baseLibraryOptions,
			)
			rule_testing.ExpectFindings(test, result, "forbiddenProjectImport")
		})
	}
}

// The bare form names no libraryDirectory, so every file is the library's and only an allowed
// specifier passes. It is how a library checked from its own root lists the rule, and a skip here
// would leave that library's every '@project' import unjudged.
func TestBoundaryNoProjectImportBareJudgesTheWholeProject(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		source   string
		options  rule.Given[BoundaryNoProjectImportOptions]
	}{
		{
			"no options at all",
			libraryRootFile,
			"import { helper } from '@project/source/Helper';\n",
			rule.Given[BoundaryNoProjectImportOptions]{},
		},
		{
			"empty options",
			libraryRootFile,
			"import { helper } from '@project/source/Helper';\n",
			rule.Configured(BoundaryNoProjectImportOptions{}),
		},
		{
			"a file under a vendored-looking path",
			baseLibraryFile,
			"import { helper } from '@project/source/Helper';\n",
			rule.Given[BoundaryNoProjectImportOptions]{},
		},
		{
			"a specifier the allowed list does not name",
			libraryRootFile,
			"const helper = require('@project/source/Helper');\n",
			rule.Configured(bareAllowingProject),
		},
		{
			"near miss on the allowed list",
			libraryRootFile,
			"import { secret } from '@project/ProjectSecret';\n",
			rule.Configured(bareAllowingProject),
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(
				test,
				BoundaryNoProjectImport,
				testCase.fileName,
				testCase.source,
				testCase.options,
			)
			rule_testing.ExpectFindings(test, result, "forbiddenProjectImport")
		})
	}
}

func TestBoundaryNoProjectImportStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name     string
		fileName string
		source   string
		options  rule.Given[BoundaryNoProjectImportOptions]
	}{
		{
			"whitelisted specifier",
			baseLibraryFile,
			"import { Project } from '@project/Project';\n",
			rule.Configured(baseLibraryOptions),
		},
		{
			"relative import",
			baseLibraryFile,
			"import { Thing } from './Thing';\n",
			rule.Configured(baseLibraryOptions),
		},
		{
			"sibling alias",
			baseLibraryFile,
			"import { Thing } from '@structure/source/Thing';\n",
			rule.Configured(baseLibraryOptions),
		},
		{
			"unrelated package",
			baseLibraryFile,
			"import { Thing } from '@projector/Thing';\n",
			rule.Configured(baseLibraryOptions),
		},
		{
			"outside the guarded library",
			"/repo/application/source/Thing.ts",
			"import { helper } from '@project/source/Helper';\n",
			rule.Configured(baseLibraryOptions),
		},
		{
			"bare, an allowed specifier",
			libraryRootFile,
			"import { Project } from '@project/Project';\n",
			rule.Configured(bareAllowingProject),
		},
		{
			"bare, a sibling alias",
			libraryRootFile,
			"import { Thing } from '@structure/source/Thing';\n",
			rule.Given[BoundaryNoProjectImportOptions]{},
		},
		{
			"bare, an unrelated package",
			libraryRootFile,
			"import { Thing } from '@projector/Thing';\n",
			rule.Given[BoundaryNoProjectImportOptions]{},
		},
		{
			"bare, a relative import",
			libraryRootFile,
			"import { Thing } from './Thing';\n",
			rule.Given[BoundaryNoProjectImportOptions]{},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(
				test,
				BoundaryNoProjectImport,
				testCase.fileName,
				testCase.source,
				testCase.options,
			)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// A finding has to land on the line the author can suppress. A node's Pos() includes its leading
// trivia, so reporting the declaration anchors the finding at the first comment above the import,
// where no `eslint-disable-next-line` can reach it.
func TestBoundaryNoProjectImportReportsAtTheSpecifier(test *testing.T) {
	test.Parallel()

	sourceText := "// Dependencies\n// a second comment\nimport { helper } from '@project/source/Helper';\\n"

	result := rule_testing.RunWithOptions(
		test,
		BoundaryNoProjectImport,
		baseLibraryFile,
		sourceText,
		baseLibraryOptions,
	)
	if len(result.Diagnostics) == 0 {
		test.Fatalf("expected a finding, got none")
	}

	line, _ := scanner.GetECMALineAndByteOffsetOfPosition(result.SourceFile, result.Diagnostics[0].Range.Pos())
	const importLine = 2 // zero-based, so the third line
	if line != importLine {
		test.Fatalf("expected the finding on the import line (%d), got line %d", importLine+1, line+1)
	}
}

// LibraryDirectory is read from the project root (#cqzwpnc). Planted above the root, `/libraries/base/` names only
// where the checkout sits: the project's own source there imports from '@project' freely, as under a plain root, and
// the library inside the root is still judged.
func TestBoundaryNoProjectImportJudgesTheSameWhereverTheProjectSits(test *testing.T) {
	test.Parallel()

	sourceText := "import { helper } from '@project/source/Helper';\n"
	options := rule.Configured(baseLibraryOptions)
	for _, projectRoot := range []string{"/work/project", "/work/libraries/base/project"} {
		test.Run(strings.ReplaceAll(strings.Trim(projectRoot, "/"), "/", "-"), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunUnderRoot(test, BoundaryNoProjectImport, projectRoot,
				projectRoot+"/source/Thing.ts", sourceText, options))
			rule_testing.ExpectFindings(test, rule_testing.RunUnderRoot(test, BoundaryNoProjectImport, projectRoot,
				projectRoot+"/libraries/base/source/Thing.ts", sourceText, options), "forbiddenProjectImport")
		})
	}
}

// cohere:system-inc/structure turns the rule on for every Structure project with its own list (#cwtg6pj), so
// the options here are read from the real embedded set through a project that extends it, not written by hand:
// the five files the set allows pass, and any other project import from the Structure library is reported.
func TestBoundaryNoProjectImportUnderTheStructureSet(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	settingsPath := filepath.Join(directory, "Cohere.ts")
	contents := []byte(settings_fixture.CohereTypeScript(`{"extends": "cohere:system-inc/structure"}`))
	if writeError := os.WriteFile(settingsPath, contents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	loaded, loadError := settings.Load(settingsPath)
	if loadError != nil {
		test.Fatal(loadError)
	}
	structureFile := filepath.Join(directory, "libraries/structure/source/services/Thing.ts")
	elements := loaded.Resolve(structureFile).RawOptionsFor(BoundaryNoProjectImport.Name)
	if len(elements) != 1 {
		test.Fatalf("the set gives %s %d option elements, want one", BoundaryNoProjectImport.Name, len(elements))
	}
	var options BoundaryNoProjectImportOptions
	if decodeError := rule.UnmarshalOptions(elements[0], &options); decodeError != nil {
		test.Fatalf("the set's options do not decode as the rule reads them: %v", decodeError)
	}

	allowed := []string{
		"@project/Project",
		"@project/ProjectThemeNames",
		"@project/ProjectOpsPages.generated",
		"@project/package.json",
		"@project/app/_theme/styles/theme.css",
	}
	for _, specifier := range allowed {
		test.Run("allows "+specifier, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, BoundaryNoProjectImport, structureFile,
				"import project from '"+specifier+"';\n", options)
			rule_testing.ExpectClean(test, result)
		})
	}
	forbidden := []string{
		"@project/ProjectSettings",
		"@project/ProjectTheme",
		"@project/ProjectThemeNamesLocal",
		"@project/ProjectOpsPages",
		"@project/app/ops/ProjectOpsPages.generated",
		"@project/source/Helper",
		"@project/tailwind.config",
	}
	for _, specifier := range forbidden {
		test.Run("reports "+specifier, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunWithOptions(test, BoundaryNoProjectImport, structureFile,
				"import project from '"+specifier+"';\n", options)
			rule_testing.ExpectFindings(test, result, "forbiddenProjectImport")
		})
	}
}
