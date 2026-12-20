package nexus

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/project_kind"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// expectFakePlacementFinding holds a result to one finding, the fake's own, at its start, naming the `tests/` folder
// it moves into.
func expectFakePlacementFinding(test *testing.T, result rule_testing.Result, folder string) {
	test.Helper()
	rule_testing.ExpectFindings(test, result, "fakeOutsideTestsFolder")
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Range.Pos() != 0 || diagnostic.Range.End() != 0 {
			test.Errorf("the finding spans %d to %d, want the file's start", diagnostic.Range.Pos(),
				diagnostic.Range.End())
		}
		want := "This file's name says it is a fake or a stub, so it is test material and moves into `" + folder +
			"`, the `tests/` folder beside the code it stands in for. A fake kept beside the product can be imported " +
			"by it and ride into what deploys, and in a `tests/` folder every reader sees it is a test's."
		if got := diagnostic.Message.Description; got != want {
			test.Errorf("the finding reads %q, want %q", got, want)
		}
	}
}

// fakeModule is a module whose test reads a stand-in for its clock, the stand-in named by each row.
func fakeModule(fakeName string) map[string]string {
	return map[string]string{
		"source/Clock.ts":    `export function now(): number { return 1; }`,
		"source/" + fakeName: `export const stoodIn = 2;`,
		"source/tests/Clock.Test.ts": `import { now } from '../Clock'; import { stoodIn } from '../` +
			strings.TrimSuffix(fakeName, ".ts") + `'; export const read = now() + stoodIn;`,
	}
}

// A file whose name holds Fake or Stub as a whole word is test material, cut into words at capitals, dashes,
// underscores and dots, so kept beside the product it is reported, at its start, and told the `tests/` folder it
// moves into.
func TestConsistencyRequireTestMaterialInTestsFolderReportsAFakeOutsideATestsFolder(test *testing.T) {
	test.Parallel()

	for _, name := range []string{
		"UserFake.ts",
		"FakeClock.ts",
		"stub-network.ts",
		"Order.Stub.ts",
		"fake_clock.ts",
		"StubbornFake.ts",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectFakePlacementFinding(test, runTestPlacement(test, fakeModule(name), "source/"+name),
				"source/tests/")
		})
	}
}

// A word holding Fake or Stub inside it is a word of its own, so `Stubborn.ts`, `Fakery.ts` and `Stubbed.ts` are the
// product's, and a fake in a `tests` folder is where it belongs.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesAWordHoldingFakeAndAFakeInItsTestsFolder(test *testing.T) {
	test.Parallel()

	for _, name := range []string{"Stubborn.ts", "Fakery.ts", "Stubbed.ts", "Faker.ts"} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := fakeModule(name)
			// The product imports it too, so it is no file of test support either.
			files["source/Main.ts"] = `import { stoodIn } from './` + strings.TrimSuffix(name, ".ts") +
				`'; export const main = stoodIn;`
			rule_testing.ExpectClean(test, runTestPlacement(test, files, "source/"+name))
		})
	}

	files := map[string]string{
		"source/Clock.ts":            `export function now(): number { return 1; }`,
		"source/tests/FakeClock.ts":  `export const stoodIn = 2;`,
		"source/tests/Clock.Test.ts": `import { now } from '../Clock'; import { stoodIn } from './FakeClock'; export const read = now() + stoodIn;`,
	}
	rule_testing.ExpectClean(test, runTestPlacement(test, files, "source/tests/FakeClock.ts"))
}

// A fake is reported by its name whoever imports it: one the product imports too is still a fake, and one only tests
// import, which an application also reads as test support, is reported once, as the fake it is.
func TestConsistencyRequireTestMaterialInTestsFolderReportsAFakeOnceWhoeverImportsIt(test *testing.T) {
	test.Parallel()

	files := fakeModule("FakeClock.ts")
	expectFakePlacementFinding(test, runTestPlacement(test, files, "source/FakeClock.ts"), "source/tests/")

	files["source/Main.ts"] = `import { stoodIn } from './FakeClock'; export const main = stoodIn;`
	expectFakePlacementFinding(test, runTestPlacement(test, files, "source/FakeClock.ts"), "source/tests/")
}

// A test named for a fake is a test first, so it reads a test's message.
func TestConsistencyRequireTestMaterialInTestsFolderReportsATestNamedForAFakeAsATest(test *testing.T) {
	test.Parallel()

	files := map[string]string{
		"source/FakeClock.ts":      `export const stoodIn = 2;`,
		"source/FakeClock.Test.ts": `import { stoodIn } from './FakeClock'; export const read = stoodIn;`,
		"source/Main.ts":           `import { stoodIn } from './FakeClock'; export const main = stoodIn;`,
	}
	expectTestPlacementFinding(test, runTestPlacement(test, files, "source/FakeClock.Test.ts"), "source/tests/")
}

// A library's single fake is judged, as its tests are, since its name alone decides, though a library's single files
// of test support are not.
func TestConsistencyRequireTestMaterialInTestsFolderJudgesALibrarysSingleFake(test *testing.T) {
	test.Parallel()

	asLibrary := func(directory string) TestMaterialOptions {
		options := testMaterialOptionsAtFixture(directory)
		options.ProjectKind = project_kind.Library
		return options
	}
	files := fakeModule("FakeClock.ts")
	expectFakePlacementFinding(test, rule_testing.RunTypedFilesWithOptionsFor(test,
		ConsistencyRequireTestMaterialInTestsFolder, files, "source/FakeClock.ts", asLibrary), "source/tests/")

	files = fakeModule("Helper.ts")
	rule_testing.ExpectClean(test, rule_testing.RunTypedFilesWithOptionsFor(test,
		ConsistencyRequireTestMaterialInTestsFolder, files, "source/Helper.ts", asLibrary))
}

// testModuleFixture is Nexus's own checkout in small: its Test under `@nexus/source/test/Test`, fakes its Test module
// ships beside it, a module of the product reading them, so no folder of them is test material, and the fakes' test,
// which imports Test by its module's name.
func testModuleFixture() map[string]string {
	return map[string]string{
		"tsconfig.json": `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"types": [],
		"paths": { "@nexus/source/*": ["./source/*"] }
	},
	"include": ["**/*.ts"]
}`,
		"source/test/Test.ts":                          `export const Test = { case(name: string): string { return name; } };`,
		"source/test/TestFake.ts":                      `export function testFake(): number { return 1; }`,
		"source/test/simulated-network/NetworkStub.ts": `export const networkStub = 1;`,
		"source/test/TestRun.ts": `import { Test } from './Test'; import { testFake } from './TestFake';
import { networkStub } from './simulated-network/NetworkStub';
export const run = Test.case('run') + testFake() + networkStub;`,
		"source/test/tests/TestFake.Test.ts": `import { Test } from '@nexus/source/test/Test';
import { testFake } from '@nexus/source/test/TestFake';
import { networkStub } from '@nexus/source/test/simulated-network/NetworkStub';
export const read = Test.case('fakes') + testFake() + networkStub;`,
	}
}

// Nexus's Test module ships fakes that build every project's tests, so a fake in it, at any depth, is its product: the
// module is the folder holding the file `@nexus/source/test/Test` resolves to. A folder named `test` that holds no
// Test is judged as any folder is, so a project's own `source/test/FakeClock.ts` is reported.
func TestConsistencyRequireTestMaterialInTestsFolderLeavesNexussTestModulesFakes(test *testing.T) {
	test.Parallel()

	files := testModuleFixture()
	rule_testing.ExpectClean(test, runTestPlacement(test, files, "source/test/TestFake.ts"))
	rule_testing.ExpectClean(test, runTestPlacement(test, files, "source/test/simulated-network/NetworkStub.ts"))

	// The same files with Test imported by a relative path, which names no module, are a project's own `test/`.
	relative := maps.Clone(files)
	relative["source/test/tests/TestFake.Test.ts"] = `import { Test } from '../Test';
import { testFake } from '../TestFake';
import { networkStub } from '../simulated-network/NetworkStub';
export const read = Test.case('fakes') + testFake() + networkStub;`
	expectFakePlacementFinding(test, runTestPlacement(test, relative, "source/test/TestFake.ts"), "source/test/tests/")

	// Test's module knows only its own folder: a fake beside it in another folder is reported.
	files["source/clock/Clock.ts"] = `export function now(): number { return 1; }`
	files["source/clock/FakeClock.ts"] = `export const stoodIn = 2;`
	files["source/clock/tests/Clock.Test.ts"] = `import { now } from '../Clock'; import { stoodIn } from '../FakeClock';
export const read = now() + stoodIn;`
	expectFakePlacementFinding(test, runTestPlacement(test, files, "source/clock/FakeClock.ts"),
		"source/clock/tests/")
}

// testMaterialMisplacedReportedOf is the run's misplaced files over a fixture, relative to its root, read as
// testMaterialReportedOf reads the folders, so a file the walk is never handed is seen too.
func testMaterialMisplacedReportedOf(test *testing.T, files map[string]string, subject string) []string {
	test.Helper()
	var misplaced []string
	ran := false
	probe := ConsistencyRequireTestMaterialInTestsFolder
	probe.Run = func(ruleContext rule.Context, options rule.Given[TestMaterialOptions]) rule.Listeners {
		settings, _ := options.Read()
		ran = true
		for _, fileName := range testMaterialFoldersOf(ruleContext.Program, settings).misplaced {
			misplaced = append(misplaced, strings.TrimPrefix(fileName, settings.ProjectRoot+"/"))
		}
		return nil
	}
	rule_testing.RunTypedFilesWithOptionsFor(test, probe, files, subject, testMaterialOptionsAtFixture)
	if !ran {
		test.Fatal("the probe never ran, so no file was read")
	}
	return misplaced
}

// A fake in node_modules is a package's, never judged, while the project's own fake beside it is: one the program
// reaches through an import, which the compiler reads as an external library's, and one the project's own
// configuration names as a root, which it does not.
func TestConsistencyRequireTestMaterialInTestsFolderNeverJudgesAFakeInNodeModules(test *testing.T) {
	test.Parallel()

	files := fakeModule("FakeClock.ts")
	files["tsconfig.json"] = `{
	"compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], "types": [] },
	"include": ["source/**/*.ts", "node_modules/clock-fakes/StubTimer.ts"],
	"exclude": []
}`
	files["node_modules/clock-fakes/package.json"] =
		`{ "name": "clock-fakes", "types": "FakeTimer.d.ts", "main": "FakeTimer.js" }`
	files["node_modules/clock-fakes/FakeTimer.d.ts"] = `export declare const timer: number;`
	files["node_modules/clock-fakes/FakeTimer.js"] = `export const timer = 1;`
	files["node_modules/clock-fakes/StubTimer.ts"] = `export const stubTimer = 1;`
	files["source/Main.ts"] = `import { timer } from 'clock-fakes'; export const main = timer;`
	misplaced := testMaterialMisplacedReportedOf(test, files, "source/Main.ts")
	if want := []string{"source/FakeClock.ts"}; !slices.Equal(misplaced, want) {
		test.Errorf("misplaced %v, want %v", misplaced, want)
	}
}
