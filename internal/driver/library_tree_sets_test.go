package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// A library's own repository, checked out inside a project with no tsconfig or settings file of its own, is judged by
// its own set, recognized by its tree (#c8hbhd2). These run cohere whole at the project's root, over submodules
// holding stand-ins for nexus's and Base's markers.

// The stand-in markers, at the root of each submodule, and what each says.
const (
	treeNexusMarkerPath = "libraries/nexus/source/capabilities/Capability.ts"
	treeNexusMarker     = "export function defineCapability(): void {}\n"
	treeBaseMarkerPath  = "libraries/base/source/foundation/module/BaseModule.ts"
	treeBaseMarker      = "export class BaseModule {}\n"
)

// The sets lines a root run prints for each submodule, recognized by its tree or on the house stack, and the root's
// own, which no submodule's outcome reaches.
const (
	treeNexusSetsLine = "\nlibraries/nexus sets: extends cohere:system-inc/nexus, since " +
		"source/capabilities/Capability.ts exports defineCapability, and there is no Cohere.ts\n"
	treeNexusHouseSetsLine = "\nlibraries/nexus sets: cohere:typescript on every file"
	treeBaseSetsLine       = "\nlibraries/base sets: extends cohere:system-inc/base-library, since " +
		"source/foundation/module/BaseModule.ts exports BaseModule and source/api and source/modules are " +
		"directories, and there is no Cohere.ts\n"
)

// treeRootSetsLine is the root's own sets line, the run's first.
var treeRootSetsLine = regexp.MustCompile(`(?m)^sets: .*$`)

// newLibraryTreeFixture is the run cache fixture holding nexus and Base as submodules under libraries, each keeping no
// settings file, and with tsconfig, whose files name every file the program holds, so the compiler lists no
// directory: only what the run declares sees a file created where no program file sits.
func newLibraryTreeFixture(test *testing.T) *runCacheFixture {
	test.Helper()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022",`+
		`"module":"esnext","moduleResolution":"bundler"},"files":["source/a.ts","source/nested/b.ts",`+
		`"libraries/nexus/source/other/Other.ts","libraries/base/source/api/Api.ts",`+
		`"libraries/base/source/modules/Modules.ts","`+treeBaseMarkerPath+`"]}`)
	// Clones no .gitmodules declares, so no walk of the declared submodules lists their directories either.
	fixture.write("libraries/nexus/.git/HEAD", "ref: refs/heads/main\n")
	fixture.write("libraries/base/.git/HEAD", "ref: refs/heads/main\n")
	fixture.write("libraries/nexus/source/other/Other.ts", debuggedSource)
	fixture.write("libraries/base/source/api/Api.ts", debuggedSource)
	fixture.write("libraries/base/source/modules/Modules.ts", "export const modules = 1;\n")
	fixture.write(treeBaseMarkerPath, treeBaseMarker)
	// The directory nexus's marker sits in, empty, so creating the marker changes nothing the program or the walk up
	// from a program file lists.
	if createDirectoryError := os.MkdirAll(
		filepath.Join(fixture.root, "libraries", "nexus", "source", "capabilities"),
		0o755,
	); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	return fixture
}

// A root run recognizes each submodule by its tree, and an edit to nexus's marker that drops its export misses the
// cache and judges nexus's files by the house stack, while Base and the root keep the sets they had: the warm run
// says what a run with no cache says.
func TestARootRunRecognizesASubmoduleByItsTreeAndAMarkerEditReJudgesItAlone(test *testing.T) {
	test.Parallel()
	fixture := newLibraryTreeFixture(test)
	fixture.write(treeNexusMarkerPath, treeNexusMarker)
	fixture.commit()
	replayed := replayedOnce(test, fixture)
	requireSetsLine(test, replayed, treeNexusSetsLine)
	requireSetsLine(test, replayed, treeBaseSetsLine)
	rootLine := treeRootSetsLine.FindString(replayed)
	if rootLine == "" {
		test.Fatalf("the run gives the root no sets line:\n%s", replayed)
	}

	fixture.write(treeNexusMarkerPath, "export class defineCapability {}\n")
	warm := requireWarmMatchesCold(test, fixture, "nexus's marker stopped exporting defineCapability")
	requireSetsLine(test, warm, treeNexusHouseSetsLine)
	requireSetsLine(test, warm, treeBaseSetsLine)
	if strings.Contains(warm, treeNexusSetsLine) {
		test.Fatalf("nexus is still judged by its own set though its marker no longer exports defineCapability:\n%s",
			warm)
	}
	if line := treeRootSetsLine.FindString(warm); line != rootLine {
		test.Fatalf("the root's sets moved with nexus's marker, from %q to %q:\n%s", rootLine, line, warm)
	}
}

// A marker written where no program file sits, in a directory the run reads nothing from, misses the cache: the
// marker's absence is an input of the run, so the warm run recognizes the submodule as a run with no cache does.
func TestAMarkerWrittenWhereTheRunReadsNothingMissesTheCache(test *testing.T) {
	test.Parallel()
	fixture := newLibraryTreeFixture(test)
	fixture.commit()
	requireSetsLine(test, replayedOnce(test, fixture), treeNexusHouseSetsLine)

	fixture.write(treeNexusMarkerPath, treeNexusMarker)
	requireSetsLine(test, requireWarmMatchesCold(test, fixture, "nexus's marker was written"), treeNexusSetsLine)
}

// aliasTsconfig is a project's tsconfig mounting its nexus-project under the alias at target, with files naming every
// file the program holds.
func aliasTsconfig(target string) string {
	return `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
		`"moduleResolution":"bundler","paths":{"@nexus-project/*":["` + target + `"]}},` +
		`"files":["source/a.ts","source/nested/b.ts","libraries/nexus-project/source/Shared.ts"]}`
}

// The sets lines a root run prints for the nexus-project its tsconfig mounts, and for it once the mount moves.
const (
	aliasNexusProjectSetsLine = "\nlibraries/nexus-project sets: extends cohere:system-inc/nexus-project, since the " +
		"enclosing project's tsconfig maps @nexus-project/* here, and there is no Cohere.ts\n"
	aliasNexusProjectHouseSetsLine = "\nlibraries/nexus-project sets: cohere:typescript on every file"
)

// A root run recognizes the nexus-project its own tsconfig mounts under @nexus-project, a repository keeping no
// tsconfig or settings file of its own (#c8hbhd2), and an edit to the run's `paths` that stops mapping the alias onto
// it misses the cache and judges it by the house stack, while the root keeps its sets: the warm run says what a run
// with no cache says.
func TestARootRunRecognizesTheNexusProjectItsAliasMountsAndAMappingEditReJudgesIt(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("tsconfig.json", aliasTsconfig("./libraries/nexus-project/*"))
	fixture.write("libraries/nexus-project/.git/HEAD", "ref: refs/heads/main\n")
	fixture.write("libraries/nexus-project/source/Shared.ts", debuggedSource)
	fixture.commit()
	replayed := replayedOnce(test, fixture)
	requireSetsLine(test, replayed, aliasNexusProjectSetsLine)
	rootLine := treeRootSetsLine.FindString(replayed)
	if rootLine == "" {
		test.Fatalf("the run gives the root no sets line:\n%s", replayed)
	}

	fixture.write("tsconfig.json", aliasTsconfig("./elsewhere/*"))
	warm := requireWarmMatchesCold(test, fixture, "the run's tsconfig stopped mapping @nexus-project onto it")
	requireSetsLine(test, warm, aliasNexusProjectHouseSetsLine)
	if strings.Contains(warm, aliasNexusProjectSetsLine) {
		test.Fatalf("the nexus-project is still judged by its own set though the alias maps elsewhere:\n%s", warm)
	}
	if line := treeRootSetsLine.FindString(warm); line != rootLine {
		test.Fatalf("the root's sets moved with the alias, from %q to %q:\n%s", rootLine, line, warm)
	}
}

// otherProgramTsconfig is the program's tsconfig under --tsconfig: it extends nothing and maps no alias, and names
// every file the program holds, so the run's program never reads tsconfig.json, which says alone what @nexus-project
// maps onto.
const otherProgramTsconfig = `{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","module":"esnext",` +
	`"moduleResolution":"bundler"},"files":["source/a.ts","source/nested/b.ts",` +
	`"libraries/nexus-project/source/Shared.ts"]}`

// runAsAChildUnderAnotherTsconfig runs cohere as one of discovery's children run with --tsconfig, the one run under
// another tsconfig that the run cache serves (runCacheArguments): `--directory` and `--tsconfig` first, its kind
// variable set, and `--no-fix`, through the cache or with none.
func runAsAChildUnderAnotherTsconfig(fixture *runCacheFixture, cached bool) (string, int) {
	fixture.test.Helper()
	commandLine := []string{"--directory", fixture.root, "--tsconfig", "tsconfig.program.json", "--no-fix", "--verbose",
		"--no-format"}
	if !cached {
		commandLine = append(commandLine, "--no-cache")
	}
	return fixture.runAs(inProcessRun{}, fixture.root,
		[]string{projectKindVariable + "=" + string(projectKindTypeScriptProgram)}, commandLine...)
}

// A child run under --tsconfig naming a file that does not extend tsconfig.json still recognizes the nexus-project
// through tsconfig.json, which its program never reads, so an edit there moving @nexus-project off the repository
// misses the replay and judges it by the house stack, as a run with no cache does (#c8hbhd2). The root's Cohere.ts
// names its sets, so the root looks up no library through tsconfig.json either, and only the nested repository's
// tree inputs declare it.
func TestUnderAnotherTsconfigAnEditMovingTheAliasMissesTheReplay(test *testing.T) {
	test.Parallel()
	fixture := newRunCacheFixture(test)
	fixture.write("Cohere.ts", settings_fixture.CohereTypeScript(`{"extends": ["cohere:typescript"]}`))
	fixture.write("tsconfig.json", aliasTsconfig("./libraries/nexus-project/*"))
	fixture.write("tsconfig.program.json", otherProgramTsconfig)
	fixture.write("libraries/nexus-project/.git/HEAD", "ref: refs/heads/main\n")
	fixture.write("libraries/nexus-project/source/Shared.ts", debuggedSource)
	fixture.commit()
	// A run over files written this second is not recorded, so the second records and the third replays.
	runAsAChildUnderAnotherTsconfig(fixture, true)
	runAsAChildUnderAnotherTsconfig(fixture, true)
	replayed, _ := runAsAChildUnderAnotherTsconfig(fixture, true)
	if !isRunCacheReplay(replayed) {
		test.Fatalf("an unchanged tree did not replay:\n%s", replayed)
	}
	requireSetsLine(test, replayed, aliasNexusProjectSetsLine)

	fixture.write("tsconfig.json", aliasTsconfig("./elsewhere/*"))
	warm, warmExit := runAsAChildUnderAnotherTsconfig(fixture, true)
	cold, coldExit := runAsAChildUnderAnotherTsconfig(fixture, false)
	if isRunCacheReplay(warm) {
		test.Fatalf("a run after tsconfig.json stopped mapping @nexus-project onto it replayed:\n%s", warm)
	}
	if librarySetsFindings(warm) != librarySetsFindings(cold) || warmExit != coldExit {
		test.Fatalf("the warm run disagrees with a run with no cache:\n--- warm\n%s\n--- cold\n%s", warm, cold)
	}
	requireSetsLine(test, warm, aliasNexusProjectHouseSetsLine)
}

// structureTailwindStylesheet is Structure's own stylesheet at the root of its repository, declaring a utility no
// framework holds, so a class read as known there was read from it rather than from Tailwind's default theme.
const structureTailwindStylesheet = `@import "tailwindcss";

@utility structure-card {
    display: grid;
}
`

// Structure's own repository, recognized by its tree, has its Tailwind rules read Structure's own stylesheet,
// source/theme/styles/global.css, which structure-library's settings name: they run on a Structure file rather than
// skipping it, a class Structure's stylesheet declares is known, and one no stylesheet declares is reported (#c8hbhd2).
func TestStructuresOwnRepositoryReadsItsTailwindClassesFromItsOwnStylesheet(test *testing.T) {
	test.Parallel()
	root := zeroConfigTailwindProject(test, map[string]string{
		"source/services/network/NetworkService.ts": "export class NetworkService {}\n",
		"source/theme/styles/global.css":            structureTailwindStylesheet,
		// structure-library's settings read a variable whose name ends in className as a class list.
		"source/components/Card.ts": "export const cardClassName = 'structure-card not-a-real-class-xyz';\n",
	})
	output, _ := runCohereInProcess(test, root, "--no-fix", "--no-cache", "--verbose")
	requireSetsLine(test, output, "sets: extends cohere:system-inc/structure-library, since "+
		"source/services/network/NetworkService.ts exports NetworkService and source/components and source/theme "+
		"are directories, and there is no Cohere.ts")
	if !strings.Contains(output, `The class "not-a-real-class-xyz" is not one Tailwind knows`) {
		test.Fatalf("a class no stylesheet declares went unreported on Structure's own file:\n%s", output)
	}
	if strings.Contains(output, `The class "structure-card"`) {
		test.Fatalf("a class Structure's own stylesheet declares was reported, so its stylesheet was not read:\n%s",
			output)
	}
	for _, skip := range []string{"no Tailwind entry point is configured", "tailwindcss does not resolve"} {
		if strings.Contains(output, skip) {
			test.Fatalf("the Tailwind rules skipped Structure's file, %q:\n%s", skip, output)
		}
	}
}
