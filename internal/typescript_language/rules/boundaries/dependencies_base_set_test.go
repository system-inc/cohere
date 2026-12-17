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

// baseLayout is the slice of Base the layering cases import across, one file in each layer, by its path from Base's
// own root.
var baseLayout = map[string]string{
	"source/api/Api.ts":                           "export class Api {}",
	"source/foundation/module/BaseModule.ts":      "export class BaseModule {}",
	"source/foundation/module/BaseModuleProbe.ts": "",
	"source/api/ApiProbe.ts":                      "",
}

// baseSettings is Base's own layering as its Cohere.ts writes it from its own root (#r1wsj43): Base is a repository
// of its own wherever a project vendors it, so its file governs its files, and no set can name its folders for every
// project, since a set's globs resolve from the root of whichever repository extends it.
const baseSettings = `{"extends": "cohere:system-inc/base", "overrides": [{"files": ["source/**/*.{ts,mts,tsx}"], ` +
	`"rules": {"boundaries/dependencies": ["error", {"default": "disallow", "policies": [{"from": {"element": ` +
	`{"type": "foundation"}}, "allow": {"to": {"element": {"types": {"anyOf": ["api"]}}}}}], "elements": [` +
	`{"type": "api", "pattern": "source/api/**"}, {"type": "foundation", "pattern": "source/foundation/**"}]}]}}]}`

// Base's layering, read as its own Cohere.ts states it over the real embedded set: its foundation may import its api,
// and its api importing its foundation is reported.
func TestDependenciesUnderBasesOwnSettings(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	settingsPath := filepath.Join(directory, "Cohere.ts")
	contents := []byte(settings_fixture.CohereTypeScript(baseSettings))
	if writeError := os.WriteFile(settingsPath, contents, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	loaded, loadError := settings.Load(settingsPath)
	if loadError != nil {
		test.Fatal(loadError)
	}
	optionsAt := func(file string) DependenciesOptions {
		test.Helper()
		elements := loaded.Resolve(filepath.Join(directory, file)).RawOptionsFor(Dependencies.Name)
		if len(elements) != 1 {
			test.Fatalf("Base's settings give %s %d option elements on %s, want one", Dependencies.Name,
				len(elements), file)
		}
		options, decodeError := decodeDependenciesOptions(elements[0], rule.OptionsBase{})
		if decodeError != nil {
			test.Fatalf("Base's options do not decode as the rule reads them: %v", decodeError)
		}
		return options
	}

	test.Run("foundation imports api", func(test *testing.T) {
		test.Parallel()
		const subjectFile = "source/foundation/module/BaseModuleProbe.ts"
		source := "import { Api } from '../../api/Api';\nexport const used = Api;\n"
		expectEveryRelativeImportResolves(test, baseLayout, subjectFile, source)
		rule_testing.ExpectClean(test, runCase(test, baseLayout, subjectFile, source, optionsAt(subjectFile)))
	})
	test.Run("api imports foundation", func(test *testing.T) {
		test.Parallel()
		const subjectFile = "source/api/ApiProbe.ts"
		source := "import { BaseModule } from '../foundation/module/BaseModule';\n" +
			"export const used = BaseModule;\n"
		expectEveryRelativeImportResolves(test, baseLayout, subjectFile, source)
		rule_testing.ExpectFindings(test, runCase(test, baseLayout, subjectFile, source, optionsAt(subjectFile)),
			"noPolicyAllows")
	})
}
