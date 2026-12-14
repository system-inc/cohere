package boundaries

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// baseLayout is the slice of a vendored Base the layering cases import across, one file in each layer.
var baseLayout = map[string]string{
	"libraries/base/source/api/Api.ts":                           "export class Api {}",
	"libraries/base/source/foundation/module/BaseModule.ts":      "export class BaseModule {}",
	"libraries/base/command-line/commands/CleanCommand.ts":       "export class CleanCommand {}",
	"libraries/base/source/foundation/module/BaseModuleProbe.ts": "",
}

// cohere:system-inc/base holds Base's layering for every Base project (#x3bd9ce item 4), so the options here are
// read from the real embedded set through a project that extends it, not written by hand: Base's foundation may
// import its api, and importing its command line is reported.
func TestDependenciesUnderTheBaseSet(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	settingsPath := filepath.Join(directory, "Cohere.ts")
	contents := []byte(settings_fixture.CohereTypeScript(`{"extends": "cohere:system-inc/base"}`))
	if writeError := os.WriteFile(settingsPath, contents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	loaded, loadError := settings.Load(settingsPath)
	if loadError != nil {
		test.Fatal(loadError)
	}
	const subjectFile = "libraries/base/source/foundation/module/BaseModuleProbe.ts"
	elements := loaded.Resolve(filepath.Join(directory, subjectFile)).RawOptionsFor(Dependencies.Name)
	if len(elements) != 1 {
		test.Fatalf("the set gives %s %d option elements on a foundation file, want one", Dependencies.Name,
			len(elements))
	}
	options, decodeError := decodeDependenciesOptions(elements[0], rule.OptionsBase{})
	if decodeError != nil {
		test.Fatalf("the set's options do not decode as the rule reads them: %v", decodeError)
	}

	test.Run("foundation imports api", func(test *testing.T) {
		test.Parallel()
		source := "import { Api } from '../../api/Api';\nexport const used = Api;\n"
		expectEveryRelativeImportResolves(test, baseLayout, subjectFile, source)
		rule_testing.ExpectClean(test, runCase(test, baseLayout, subjectFile, source, options))
	})
	test.Run("foundation imports the command line", func(test *testing.T) {
		test.Parallel()
		source := "import { CleanCommand } from '../../../command-line/commands/CleanCommand';\n" +
			"export const used = CleanCommand;\n"
		expectEveryRelativeImportResolves(test, baseLayout, subjectFile, source)
		rule_testing.ExpectFindings(test, runCase(test, baseLayout, subjectFile, source, options), "noPolicyAllows")
	})
}
