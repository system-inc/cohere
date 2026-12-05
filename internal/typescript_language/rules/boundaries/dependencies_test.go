package boundaries

import (
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

/*
 * Every verdict in this file is one the installed eslint-plugin-boundaries 7.2.0 returned, driven
 * through ESLint on planted imports in a framework package and a project built on it (measured at
 * Base d6ead90c). Upstream ships no test corpus in its package, so that run is the corpus. The
 * layouts below are an invented weather almanac package and a station project of modules and workers, laid
 * out in that run's shape: the same element kinds, the same folder depths, so every relative
 * specifier climbs as far as it did there, and the same right-hand suffix matches. The options are
 * two blocks of that shape, with the elements inside the options as this port reads them.
 */

// almanacPackageOptions keeps the package's layers pointing one way: the command line may reach api
// and foundation, foundation may reach api, and anything else between them is refused.
const almanacPackageOptions = `{
	"default": "disallow",
	"policies": [
		{"from": {"element": {"type": "cli"}}, "allow": {"to": {"element": {"types": {"anyOf": ["api", "foundation"]}}}}},
		{"from": {"element": {"type": "foundation"}}, "allow": {"to": {"element": {"types": {"anyOf": ["api"]}}}}}
	],
	"elements": [
		{"type": "api", "pattern": "packages/almanac/source/api/**"},
		{"type": "foundation", "pattern": "packages/almanac/source/foundation/**"},
		{"type": "cli", "pattern": "packages/almanac/command-line/**"}
	]
}`

// projectModuleMessage is the project block's own words on its one policy.
const projectModuleMessage = "A module cannot import from a worker. A worker is what loads the module, so the import ties the module to that one worker and carries the worker's imports into every other worker that loads it. Put the shared piece in a module and hand it in."

// projectModuleOptions is the project block: a module may not import a worker, and anything else is allowed.
const projectModuleOptions = `{
	"default": "allow",
	"policies": [
		{"from": {"element": {"type": "project-module"}}, ` +
	`"disallow": {"to": {"element": {"type": "project-worker"}}}, "message": "` + projectModuleMessage + `"}
	],
	"elements": [
		{"type": "project-module", "pattern": "source/modules/*", "capture": ["moduleName"]},
		{"type": "project-source", "pattern": "source/*"},
		{"type": "project-worker", "pattern": "workers/*", "capture": ["workerName"]}
	]
}`

func decodeForTest(test *testing.T, raw string) DependenciesOptions {
	test.Helper()
	decoded, decodeDependenciesOptionsError := decodeDependenciesOptions([]byte(raw), rule.OptionsBase{})
	if decodeDependenciesOptionsError != nil {
		test.Fatalf("decoding the options: %v", decodeDependenciesOptionsError)
	}
	return decoded
}

// almanacLayout is the slice of the package the package-boundary cases import across.
var almanacLayout = map[string]string{
	"packages/almanac/source/api/forecast/client/driver/ForecastClientDriver.ts": "export class ForecastClientDriver {}",
	"packages/almanac/source/foundation/reading/Reading.ts":                      "export class Reading {}",
	"packages/almanac/source/foundation/station/Station.ts":                      "export class Station {}",
	"packages/almanac/source/modules/humidity/HumidityModule.ts":                 "export class HumidityModule {}",
	"packages/almanac/libraries/units/source/time/SunriseTime.ts":                "export class SunriseTime {}",
	"packages/almanac/command-line/commands/ObserveCommand.ts":                   "export class ObserveCommand {}",
	"node_modules/zod/package.json":                                              `{"name": "zod", "version": "1.0.0", "types": "index.d.ts"}`,
	"node_modules/zod/index.d.ts":                                                "export declare const z: number;",
}

// projectLayout is the slice of a project built on the package that the module-boundary cases import
// across.
var projectLayout = map[string]string{
	"workers/collector/CollectorWorker.ts":                  "export class CollectorWorker {}",
	"workers/collector/index.ts":                            "export { CollectorWorker } from './CollectorWorker';",
	"workers/archive/ArchiveWorker.ts":                      "export class ArchiveWorker {}",
	"source/common/ReadingUnitType.ts":                      "export type ReadingUnitType = 'Celsius';",
	"source/modules/wind-speed/WindSpeedSampler.ts":         "export class WindSpeedSampler {}",
	"packages/almanac/source/foundation/reading/Reading.ts": "export class Reading {}",
	"vendor/workers/thing/Thing.ts":                         "export class Thing {}",
	// A package whose types sit under a `workers/<name>/` folder, so its resolved path ends in a suffix
	// the worker pattern matches. Upstream never asks: a dependency whose module origin is not local
	// is skipped before any element is described (Dependencies.js, `isLocalDependency`).
	"node_modules/worker-kit/package.json":                 `{"name": "worker-kit", "version": "1.0.0", "types": "workers/collector/index.d.ts"}`,
	"node_modules/worker-kit/workers/collector/index.d.ts": "export declare const kit: number;",
}

func runCase(
	test *testing.T,
	layout map[string]string,
	subjectFile string,
	source string,
	options DependenciesOptions,
) rule_testing.Result {
	test.Helper()
	files := map[string]string{subjectFile: source}
	for name, contents := range layout {
		if name != subjectFile {
			files[name] = contents
		}
	}
	return rule_testing.RunTypedFilesWithOptions(test, Dependencies, files, subjectFile, options)
}

type dependencyCase struct {
	name    string
	file    string
	source  string
	wantIds []string
}

// relativeSpecifier finds the relative specifiers a fixture's source names.
var relativeSpecifier = regexp.MustCompile(`(?:from|import\(|import) '(\.[^']*)'`)

// expectEveryRelativeImportResolves refuses a clean fixture whose relative imports reach no file.
//
// A specifier that climbs one directory too many resolves to nothing, the rule skips it as upstream
// would, and the case passes having checked nothing. That happened here: "a module imports the command
// line" climbed four levels where three reach the package, and a mutant that checked files belonging to no
// element survived the whole suite because of it. A case that means to import nothing says so in its
// name.
func expectEveryRelativeImportResolves(test *testing.T, layout map[string]string, file string, source string) {
	test.Helper()
	for _, match := range relativeSpecifier.FindAllStringSubmatch(source, -1) {
		target := path.Clean(path.Join(path.Dir(file), match[1]))
		_, isFile := layout[target+".ts"]
		_, isIndex := layout[target+"/index.ts"]
		if !isFile && !isIndex {
			test.Fatalf(
				"%q from %s reaches no file in the layout (%s), so this clean case checked nothing",
				match[1],
				file,
				target,
			)
		}
	}
}

func runCases(test *testing.T, layout map[string]string, options DependenciesOptions, cases []dependencyCase) {
	test.Helper()
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runCase(test, layout, testCase.file, testCase.source, options)
			if len(testCase.wantIds) == 0 {
				if !strings.Contains(testCase.name, "does not exist") {
					expectEveryRelativeImportResolves(test, layout, testCase.file, testCase.source)
				}
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
		})
	}
}

const apiFile = "packages/almanac/source/api/forecast/client/ForecastClient.ts"
const foundationFile = "packages/almanac/source/foundation/reading/ReadingHandler.ts"

func TestDependenciesPackageBoundary(test *testing.T) {
	test.Parallel()
	options := decodeForTest(test, almanacPackageOptions)

	runCases(test, almanacLayout, options, []dependencyCase{
		// api reaches nothing, in every shape upstream sees a dependency.
		{
			"api imports foundation",
			apiFile,
			"import { Reading } from '../../../foundation/reading/Reading';\nexport const x = Reading;",
			[]string{"noPolicyAllows"},
		},
		{
			"api imports a foundation type",
			apiFile,
			"import type { Reading } from '../../../foundation/reading/Reading';\nexport type X = Reading;",
			[]string{"noPolicyAllows"},
		},
		{
			"api imports the command line",
			apiFile,
			"import { ObserveCommand } from '../../../../command-line/commands/ObserveCommand';\nexport const x = ObserveCommand;",
			[]string{"noPolicyAllows"},
		},
		{
			"api re-exports all of foundation",
			apiFile,
			"export * from '../../../foundation/reading/Reading';",
			[]string{"noPolicyAllows"},
		},
		{
			"api re-exports from foundation",
			apiFile,
			"export { Reading } from '../../../foundation/reading/Reading';",
			[]string{"noPolicyAllows"},
		},
		{
			"api imports foundation dynamically",
			apiFile,
			"export const x = import('../../../foundation/reading/Reading');",
			[]string{"noPolicyAllows"},
		},
		{
			"api imports foundation for its side effects",
			apiFile,
			"import '../../../foundation/reading/Reading';",
			[]string{"noPolicyAllows"},
		},

		// What upstream never checks.
		{
			"api imports itself",
			apiFile,
			"import { ForecastClientDriver } from './driver/ForecastClientDriver';\nexport const x = ForecastClientDriver;",
			nil,
		},
		{
			"api imports a module, which is no element",
			apiFile,
			"import { HumidityModule } from '../../../modules/humidity/HumidityModule';\nexport const x = HumidityModule;",
			nil,
		},
		{
			"api imports a nested library, which is no element",
			apiFile,
			"import { SunriseTime } from '../../../../libraries/units/source/time/SunriseTime';\nexport const x = SunriseTime;",
			nil,
		},
		{"api imports a package", apiFile, "import { z } from 'zod';\nexport const x = z;", nil},
		{
			"api imports a file that does not exist",
			apiFile,
			"import { Missing } from '../../../foundation/reading/DoesNotExist';\nexport const x = Missing;",
			nil,
		},

		// foundation may reach api and nothing else.
		{
			"foundation imports api",
			foundationFile,
			"import { ForecastClientDriver } from '../../api/forecast/client/driver/ForecastClientDriver';\nexport const x = ForecastClientDriver;",
			nil,
		},
		{
			"foundation imports the command line",
			foundationFile,
			"import { ObserveCommand } from '../../../command-line/commands/ObserveCommand';\nexport const x = ObserveCommand;",
			[]string{"noPolicyAllows"},
		},
		{
			"foundation imports a module",
			foundationFile,
			"import { HumidityModule } from '../../modules/humidity/HumidityModule';\nexport const x = HumidityModule;",
			nil,
		},
		{
			"foundation imports across its own folders",
			foundationFile,
			"import { Reading } from './Reading';\nimport { Station } from '../station/Station';\nexport const x = [Reading, Station];",
			nil,
		},

		// A file that is no element is never checked, whatever it imports.
		{
			"a module imports the command line",
			"packages/almanac/source/modules/humidity/HumidityService.ts",
			"import { ObserveCommand } from '../../../command-line/commands/ObserveCommand';\nexport const x = ObserveCommand;",
			nil,
		},
	})
}

const moduleFile = "source/modules/rainfall/RainfallModule.ts"

func TestDependenciesProjectModuleBoundary(test *testing.T) {
	test.Parallel()
	options := decodeForTest(test, projectModuleOptions)

	runCases(test, projectLayout, options, []dependencyCase{
		{
			"a module imports a worker",
			moduleFile,
			"import { CollectorWorker } from '../../../workers/collector/CollectorWorker';\nexport const x = CollectorWorker;",
			[]string{"policyMessage"},
		},
		{
			"a module imports a worker's type",
			moduleFile,
			"import type { CollectorWorker } from '../../../workers/collector/CollectorWorker';\nexport type X = CollectorWorker;",
			[]string{"policyMessage"},
		},
		{
			"a module imports a worker's index",
			moduleFile,
			"import { CollectorWorker } from '../../../workers/collector/index';\nexport const x = CollectorWorker;",
			[]string{"policyMessage"},
		},
		{
			"a module imports a worker dynamically",
			moduleFile,
			"export const x = import('../../../workers/collector/CollectorWorker');",
			[]string{"policyMessage"},
		},

		// Upstream matches a pattern against the right-hand end of a path, so a folder named `workers`
		// anywhere is a worker. Measured on the installed build with `source/*`, which claimed the
		// package's own source/foundation folder as its element.
		{
			"a module imports a nested workers folder",
			moduleFile,
			"import { Thing } from '../../../vendor/workers/thing/Thing';\nexport const x = Thing;",
			[]string{"policyMessage"},
		},

		{
			"a module imports common source",
			moduleFile,
			"import type { ReadingUnitType } from '../../common/ReadingUnitType';\nexport type X = ReadingUnitType;",
			nil,
		},
		{
			"a module imports another module",
			moduleFile,
			"import { WindSpeedSampler } from '../wind-speed/WindSpeedSampler';\nexport const x = WindSpeedSampler;",
			nil,
		},
		{
			"a module imports a package laid out like a worker",
			moduleFile,
			"import { kit } from 'worker-kit';\nexport const x = kit;",
			nil,
		},
		{
			"a module imports the package",
			moduleFile,
			"import { Reading } from '../../../packages/almanac/source/foundation/reading/Reading';\nexport const x = Reading;",
			nil,
		},
		{
			"a worker imports another worker",
			"workers/collector/Routes.ts",
			"import { ArchiveWorker } from '../archive/ArchiveWorker';\nexport const x = ArchiveWorker;",
			nil,
		},
		{
			"common source imports a worker",
			"source/common/Helper.ts",
			"import { CollectorWorker } from '../../workers/collector/CollectorWorker';\nexport const x = CollectorWorker;",
			nil,
		},
	})
}

// The custom message is the policy's own words, unchanged.
func TestDependenciesUsesThePolicyMessage(test *testing.T) {
	test.Parallel()
	options := decodeForTest(test, projectModuleOptions)
	result := runCase(
		test,
		projectLayout,
		moduleFile,
		"import { CollectorWorker } from '../../../workers/collector/CollectorWorker';\nexport const x = CollectorWorker;",
		options,
	)
	rule_testing.ExpectFindings(test, result, "policyMessage")
	if result.Diagnostics[0].Message.Description != projectModuleMessage {
		test.Fatalf("expected the policy's message unchanged, got %q", result.Diagnostics[0].Message.Description)
	}
}

// A policy that matched by disallow without a message of its own still says which layers.
func TestDependenciesWordsAnUnmessagedDisallow(test *testing.T) {
	test.Parallel()
	options := decodeForTest(
		test,
		strings.Replace(projectModuleOptions, `, "message": "`+projectModuleMessage+`"`, "", 1),
	)
	result := runCase(
		test,
		projectLayout,
		moduleFile,
		"import { CollectorWorker } from '../../../workers/collector/CollectorWorker';\nexport const x = CollectorWorker;",
		options,
	)
	rule_testing.ExpectFindings(test, result, "policyDisallows")
	description := result.Diagnostics[0].Message.Description
	if !strings.Contains(description, `"project-module"`) || !strings.Contains(description, `"project-worker"`) {
		test.Fatalf("expected the message to name both layers, got %q", description)
	}
}

// The last policy to match decides, and within one policy disallow is checked before allow.
func TestDependenciesLastMatchingPolicyDecides(test *testing.T) {
	test.Parallel()
	options := decodeForTest(test, `{
		"default": "disallow",
		"policies": [
			{"from": {"element": {"type": "foundation"}}, "allow": {"to": {"element": {"type": "cli"}}}},
			{"from": {"element": {"type": "foundation"}}, "disallow": {"to": {"element": {"type": "cli"}}}, "allow": {"to": {"element": {"type": "cli"}}}}
		],
		"elements": [
			{"type": "foundation", "pattern": "packages/almanac/source/foundation/**"},
			{"type": "cli", "pattern": "packages/almanac/command-line/**"}
		]
	}`)
	result := runCase(
		test,
		almanacLayout,
		foundationFile,
		"import { ObserveCommand } from '../../../command-line/commands/ObserveCommand';\nexport const x = ObserveCommand;",
		options,
	)
	rule_testing.ExpectFindings(test, result, "policyDisallows")

	reversed := decodeForTest(test, `{
		"default": "disallow",
		"policies": [
			{"from": {"element": {"type": "foundation"}}, "disallow": {"to": {"element": {"type": "cli"}}}},
			{"from": {"element": {"type": "foundation"}}, "allow": {"to": {"element": {"type": "cli"}}}}
		],
		"elements": [
			{"type": "foundation", "pattern": "packages/almanac/source/foundation/**"},
			{"type": "cli", "pattern": "packages/almanac/command-line/**"}
		]
	}`)
	rule_testing.ExpectClean(test, runCase(
		test,
		almanacLayout,
		foundationFile,
		"import { ObserveCommand } from '../../../command-line/commands/ObserveCommand';\nexport const x = ObserveCommand;",
		reversed,
	))
}

// An entry's own from wins over its policy's, field by field. Measured on the installed build: a policy
// from cli whose disallow names from foundation refuses foundation, and the same policy without the
// entry's from is clean.
func TestDependenciesEntrySelectorWinsOverThePolicys(test *testing.T) {
	test.Parallel()
	elements := `"elements": [
		{"type": "foundation", "pattern": "packages/almanac/source/foundation/**"},
		{"type": "cli", "pattern": "packages/almanac/command-line/**"}
	]`
	source := "import { ObserveCommand } from '../../../command-line/commands/ObserveCommand';\nexport const x = ObserveCommand;"

	entryWins := decodeForTest(
		test,
		`{"default": "allow", "policies": [{"from": {"element": {"type": "cli"}}, `+
			`"disallow": {"from": {"element": {"type": "foundation"}}, "to": {"element": {"type": "cli"}}}}], `+
			elements+
			`}`,
	)
	rule_testing.ExpectFindings(
		test,
		runCase(test, almanacLayout, foundationFile, source, entryWins),
		"policyDisallows",
	)

	outerOnly := decodeForTest(
		test,
		`{"default": "allow", "policies": [{"from": {"element": {"type": "cli"}}, `+
			`"disallow": {"to": {"element": {"type": "cli"}}}}], `+
			elements+
			`}`,
	)
	rule_testing.ExpectClean(test, runCase(test, almanacLayout, foundationFile, source, outerOnly))
}

// Within one side of a dependency, an entry's `types` replaces its policy's, the same shallow merge
// as `type`.
func TestDependenciesEntryTypesWinOverThePolicys(test *testing.T) {
	test.Parallel()
	elements := `"elements": [
		{"type": "foundation", "pattern": "packages/almanac/source/foundation/**"},
		{"type": "cli", "pattern": "packages/almanac/command-line/**"}
	]`
	source := "import { ObserveCommand } from '../../../command-line/commands/ObserveCommand';\nexport const x = ObserveCommand;"
	options := decodeForTest(
		test,
		`{"default": "allow", "policies": [{"to": {"element": {"types": {"anyOf": ["foundation"]}}}, `+
			`"disallow": {"to": {"element": {"types": {"anyOf": ["cli"]}}}}}], `+
			elements+
			`}`,
	)
	rule_testing.ExpectFindings(test, runCase(test, almanacLayout, foundationFile, source, options), "policyDisallows")
}

// A rule-level message words every violation no policy words itself.
func TestDependenciesUsesTheRuleMessageWhenNoPolicyHasOne(test *testing.T) {
	test.Parallel()
	options := decodeForTest(test, strings.Replace(
		almanacPackageOptions,
		`"default": "disallow",`,
		`"default": "disallow", "message": "Layers point one way.",`,
		1,
	))
	result := runCase(
		test,
		almanacLayout,
		apiFile,
		"import { Reading } from '../../../foundation/reading/Reading';\nexport const x = Reading;",
		options,
	)
	rule_testing.ExpectFindings(test, result, "policyMessage")
	if result.Diagnostics[0].Message.Description != "Layers point one way." {
		test.Fatalf("expected the rule's message, got %q", result.Diagnostics[0].Message.Description)
	}
}

// The finding lands on the specifier string, where upstream puts it, and not on the comment above.
func TestDependenciesReportsAtTheSpecifier(test *testing.T) {
	test.Parallel()
	options := decodeForTest(test, almanacPackageOptions)
	source := "// Dependencies\nimport { Reading } from '../../../foundation/reading/Reading';\nexport const x = Reading;"
	result := runCase(test, almanacLayout, apiFile, source, options)
	rule_testing.ExpectFindings(test, result, "noPolicyAllows")

	text := result.SourceFile.Text()
	span := text[result.Diagnostics[0].Range.Pos():result.Diagnostics[0].Range.End()]
	if strings.TrimSpace(span) != "'../../../foundation/reading/Reading'" {
		test.Fatalf("expected the finding on the specifier, got %q", span)
	}
	line, _ := scanner.GetECMALineAndByteOffsetOfPosition(
		result.SourceFile,
		scanner.SkipTrivia(text, result.Diagnostics[0].Range.Pos()),
	)
	if line != 1 {
		test.Fatalf("expected the finding on the import's line (2), got line %d", line+1)
	}
}

// The stated divergence: upstream reads a bare `require('…')`, and this port does not. Pinned so a
// later `require` branch arrives with a fixture that proves it rather than replacing this silently.
func TestDependenciesRequireInTypeScriptIsTheMeasuredDivergence(test *testing.T) {
	test.Parallel()
	options := decodeForTest(test, almanacPackageOptions)
	result := runCase(
		test,
		almanacLayout,
		apiFile,
		"declare const require: (name: string) => unknown;\nexport const x = require('../../../foundation/reading/Reading');",
		options,
	)
	rule_testing.ExpectClean(test, result)
}

func TestDependenciesElementMembership(test *testing.T) {
	test.Parallel()
	project := decodeForTest(test, projectModuleOptions).Elements
	almanac := decodeForTest(test, almanacPackageOptions).Elements

	cases := []struct {
		path      string
		elements  []elementDescriptor
		wantType  string
		wantPath  string
		wantFound bool
	}{
		{"source/modules/rainfall/RainfallModule.ts", project, "project-module", "source/modules/rainfall", true},
		{"source/modules/rainfall/deep/Thing.ts", project, "project-module", "source/modules/rainfall", true},
		{"source/common/Thing.ts", project, "project-source", "source/common", true},
		{"source/Thing.ts", project, "", "", false},
		{"workers/collector/CollectorWorker.ts", project, "project-worker", "workers/collector", true},
		// The right-hand matching upstream documents, and that a project block over a package depends on.
		{
			"packages/almanac/source/foundation/reading/Reading.ts",
			project,
			"project-source",
			"packages/almanac/source/foundation",
			true,
		},
		{
			"packages/almanac/source/modules/humidity/HumidityModule.ts",
			project,
			"project-module",
			"packages/almanac/source/modules/humidity",
			true,
		},
		// micromatch's default keeps `*` and `**` out of a dot segment.
		{"workers/collector/.cache/state.ts", project, "", "", false},
		{"workers/.hidden/state.ts", project, "", "", false},
		// The shortest matching suffix wins, so a workers folder inside a module is a worker.
		{
			"source/modules/rainfall/workers/collector/Thing.ts",
			project,
			"project-worker",
			"source/modules/rainfall/workers/collector",
			true,
		},
		{
			"packages/almanac/source/api/forecast/client/ForecastClient.ts",
			almanac,
			"api",
			"packages/almanac/source/api",
			true,
		},
		{
			"packages/almanac/source/foundation/reading/Reading.ts",
			almanac,
			"foundation",
			"packages/almanac/source/foundation",
			true,
		},
		{"packages/almanac/command-line/almanac-cli.ts", almanac, "cli", "packages/almanac/command-line", true},
		{"packages/almanac/source/modules/humidity/HumidityModule.ts", almanac, "", "", false},
	}
	for _, testCase := range cases {
		got, found := describeElement(testCase.path, testCase.elements)
		if found != testCase.wantFound || got.Type != testCase.wantType || got.Path != testCase.wantPath {
			test.Errorf("%s: expected (%q, %q, %v), got (%q, %q, %v)", testCase.path,
				testCase.wantType, testCase.wantPath, testCase.wantFound, got.Type, got.Path, found)
		}
	}
}

// Every shape this port does not decide is refused by name rather than loaded and half applied.
func TestDependenciesRefusesWhatItDoesNotPort(test *testing.T) {
	test.Parallel()
	elements := `"elements": [{"type": "api", "pattern": "api/**"}]`
	cases := []struct {
		name      string
		raw       string
		wantError string
	}{
		{"no options", ``, "needs its options"},
		{"no elements", `{"default": "disallow"}`, "has no elements"},
		{
			"a legacy string selector",
			`{"policies": [{"from": "api", "allow": "api"}], ` + elements + `}`,
			"legacy string selectors",
		},
		{
			"a captured selector",
			`{"policies": [{"from": {"element": {"type": "api", "captured": {"name": "x"}}}, ` +
				`"allow": {"to": {"element": {"type": "api"}}}}], ` +
				elements +
				`}`,
			"captured",
		},
		{
			"a file selector",
			`{"policies": [{"from": {"file": {"path": "x"}}, "allow": {"to": {"element": {"type": "api"}}}}], ` +
				elements +
				`}`,
			"file",
		},
		{
			"an allOf query",
			`{"policies": [{"from": {"element": {"types": {"allOf": ["api"]}}}, ` +
				`"allow": {"to": {"element": {"type": "api"}}}}], ` +
				elements +
				`}`,
			"allOf",
		},
		{
			"a type pattern",
			`{"policies": [{"from": {"element": {"type": "api*"}}, "allow": {"to": {"element": {"type": "api"}}}}], ` +
				elements +
				`}`,
			"micromatch pattern",
		},
		{"a templated message", `{"message": "{{from.type}} may not", ` + elements + `}`, "template"},
		{"the legacy rules key", `{"rules": [], ` + elements + `}`, "rules"},
		{"checkInternals true", `{"checkInternals": true, ` + elements + `}`, "checkInternals"},
		{"file mode", `{"elements": [{"type": "api", "pattern": "api/**", "mode": "file"}]}`, "folder mode"},
		{"a brace pattern", `{"elements": [{"type": "api", "pattern": "{api,client}/**"}]}`, "brace or extglob"},
		{"a basePattern", `{"elements": [{"type": "api", "pattern": "api/**", "basePattern": "x"}]}`, "basePattern"},
		{
			"a dependency selector",
			`{"policies": [{"dependency": {"kind": "type"}, "allow": {"to": {"element": {"type": "api"}}}}], ` +
				elements +
				`}`,
			"dependency",
		},
		{
			"a policy that decides nothing",
			`{"policies": [{"from": {"element": {"type": "api"}}}], ` + elements + `}`,
			"neither allow nor disallow",
		},
		{"an unknown default", `{"default": "deny", ` + elements + `}`, "default"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			_, decodeDependenciesOptionsError := decodeDependenciesOptions([]byte(testCase.raw), rule.OptionsBase{})
			if decodeDependenciesOptionsError == nil {
				test.Fatalf("expected a refusal mentioning %q, the options loaded", testCase.wantError)
			}
			if !strings.Contains(decodeDependenciesOptionsError.Error(), testCase.wantError) {
				test.Fatalf(
					"expected a refusal mentioning %q, got %v",
					testCase.wantError,
					decodeDependenciesOptionsError,
				)
			}
		})
	}
}

// Both blocks of the shape a framework config writes load, and the root is anchored where the config was
// written.
func TestDependenciesDecodesBothBlocksAndAnchorsTheRoot(test *testing.T) {
	test.Parallel()
	for _, raw := range []string{almanacPackageOptions, projectModuleOptions} {
		decoded, decodeDependenciesOptionsError := decodeDependenciesOptions(
			[]byte(raw),
			rule.OptionsBase{ConfigurationDirectory: "/repo", ProjectRoot: "/elsewhere"},
		)
		if decodeDependenciesOptionsError != nil {
			test.Fatalf("a block of the framework's shape was refused: %v", decodeDependenciesOptionsError)
		}
		if root := decoded.Root; root != "/repo" {
			test.Fatalf("expected the root at the config's directory, got %q", root)
		}
	}
	decoded, decodeDependenciesOptionsError := decodeDependenciesOptions(
		[]byte(projectModuleOptions),
		rule.OptionsBase{ProjectRoot: "/project"},
	)
	if decodeDependenciesOptionsError != nil {
		test.Fatal(decodeDependenciesOptionsError)
	}
	if root := decoded.Root; root != "/project" {
		test.Fatalf("expected the project root when the config's directory is unknown, got %q", root)
	}

}
